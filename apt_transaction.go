package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

type aptFile struct{ Name, Before, After string }
type aptBackup struct {
	Distro, Code, Mirror string
	Files                []aptFile
}
type aptSystem struct {
	repository
	dir    string
	update func(context.Context) error
}

func updateAPT(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "apt-get", "-o", "APT::Update::Error-Mode=any", "-o", "Acquire::Retries=1", "-o", "Acquire::http::Timeout=15", "-o", "Acquire::https::Timeout=15", "update")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	route(cmd, false)
	return cmd.Run()
}

var aptFilename = regexp.MustCompile(`^(sources\.list|sources\.list\.d/[A-Za-z0-9_.-]+\.(list|sources))$`)

func (s aptSystem) backupDir() string { return filepath.Join(s.dir, "rahkit-backups") }
func (s aptSystem) config(name string) (string, error) {
	if !aptFilename.MatchString(name) {
		return "", errors.New("invalid APT file path")
	}
	path := filepath.Join(s.dir, name)
	if !regularFile(path) {
		return "", fmt.Errorf("expected a regular file at %s", path)
	}
	return path, nil
}

func (s aptSystem) inspect(base, security, previous string) (aptBackup, []string, error) {
	result := aptBackup{Distro: s.id, Code: s.code, Mirror: base}
	e := s.editor(base, security, previous)
	names := []string{"sources.list"}
	parts := filepath.Join(s.dir, "sources.list.d")
	if err := checkDirs(parts); err != nil {
		return result, nil, err
	}
	entries, err := os.ReadDir(parts)
	if err != nil && !os.IsNotExist(err) {
		return result, nil, err
	}
	for _, entry := range entries {
		name := "sources.list.d/" + entry.Name()
		if aptFilename.MatchString(name) {
			names = append(names, name)
		}
	}
	for _, name := range names {
		path := filepath.Join(s.dir, name)
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			continue
		}
		if !regularFile(path) {
			fmt.Println("Skipping non-regular file", path)
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return result, nil, err
		}
		before := string(b)
		after := e.rewrite(name, before)
		if before != after {
			result.Files = append(result.Files, aptFile{name, before, after})
		}
	}
	if base != "" && !e.mainFound {
		return result, e.rows, fmt.Errorf("no recognized base repository for %s in %s, leaving sources unchanged", s.code, s.dir)
	}
	return result, e.rows, nil
}

// Use a private system directory, separate from user-editable profile data.
func (s aptSystem) latest() (aptBackup, string, error) {
	var b aptBackup
	dir := s.backupDir()
	if err := checkDirs(dir); err != nil {
		return b, "", err
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return b, "", nil
	}
	if err != nil {
		return b, "", err
	}
	for i := len(entries) - 1; i >= 0; i-- {
		name := entries[i].Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		path := filepath.Join(dir, name)
		if !regularFile(path) {
			return b, "", errors.New("unexpected backup file type")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return b, "", err
		}
		if err = json.Unmarshal(raw, &b); err != nil {
			return b, "", err
		}
		if b.Distro != s.id || b.Code != s.code {
			return aptBackup{}, "", nil
		}
		return b, path, nil
	}
	return b, "", nil
}

func (s aptSystem) lock() (*os.File, error) {
	dir := s.backupDir()
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		return nil, errors.New("expected a private, owned backup directory")
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// Recheck the contents immediately before replacement. Never overwrite
// edits made by an administrator since the preview or backup.
func (s aptSystem) replace(f aptFile, revert bool) error {
	path, err := s.config(f.Name)
	if err != nil {
		return err
	}
	from, to := f.Before, f.After
	if revert {
		from, to = to, from
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if revert && string(current) == to {
		return nil
	}
	if string(current) != from {
		return fmt.Errorf("%s changed independently, refusing to overwrite", path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".rahkit-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	st := info.Sys().(*syscall.Stat_t)
	if os.Geteuid() == 0 {
		err = tmp.Chown(int(st.Uid), int(st.Gid))
	}
	if err == nil {
		_, err = tmp.WriteString(to)
	}
	if err == nil {
		err = tmp.Chmod(info.Mode().Perm())
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (s aptSystem) apply(ctx context.Context, b aptBackup) error {
	if len(b.Files) == 0 {
		return errors.New("no changes to apply")
	}
	path := filepath.Join(s.backupDir(), time.Now().UTC().Format("20060102T150405.000000000Z")+".json")
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if err = save(path, data); err != nil {
		return err
	}
	fmt.Println("Backup saved to", path)
	written := 0
	for _, f := range b.Files {
		if err = ctx.Err(); err != nil {
			break
		}
		if err = s.replace(f, false); err != nil {
			break
		}
		written++
	}
	if err == nil {
		err = s.update(ctx)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		return nil
	}
	var rollback error
	for _, f := range b.Files[:written] {
		rollback = errors.Join(rollback, s.replace(f, true))
	}
	if rollback != nil {
		return fmt.Errorf("update failed (%v), rollback incomplete (%v). Backup: %s", err, rollback, path)
	}
	if e := os.Rename(path, path+".failed"); e != nil {
		return errors.Join(err, e)
	}
	return fmt.Errorf("change failed, previous APT sources restored: %w", err)
}

func (s aptSystem) restore(b aptBackup, path string) error {
	if path == "" {
		return errors.New("no previous RahKit APT backup for this release")
	}
	// Check all files before touching any of them. A partially interrupted
	// apply can leave a mix of originals and replacements.
	for _, f := range b.Files {
		target, err := s.config(f.Name)
		if err != nil {
			return err
		}
		current, err := os.ReadFile(target)
		if err != nil {
			return err
		}
		if string(current) != f.After && string(current) != f.Before {
			return fmt.Errorf("manual changes in %s, refusing to overwrite. Backup: %s", target, path)
		}
	}
	for _, f := range b.Files {
		if err := s.replace(f, true); err != nil {
			return err
		}
	}
	if err := os.Rename(path, path+".restored"); err != nil {
		return err
	}
	fmt.Println("Previous APT sources restored. Run apt-get update when connected.")
	return nil
}

func (s aptSystem) change(base, security string, restore bool, ask func(string) string) error {
	if os.Geteuid() != 0 {
		return errors.New("use root for system-wide APT changes")
	}
	lock, err := s.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	previous, path, err := s.latest()
	if err != nil {
		return err
	}
	var plan aptBackup
	if restore {
		if path == "" {
			return errors.New("no previous RahKit APT backup for this release")
		}
		fmt.Println("Restore from", path)
		plan = previous
	} else {
		var rows []string
		plan, rows, err = s.inspect(base, security, previous.Mirror)
		if err != nil {
			return err
		}
		if len(plan.Files) == 0 {
			fmt.Println("APT already uses these repositories.")
			return nil
		}
		fmt.Println("Current distribution sources:")
		for _, row := range rows {
			fmt.Println(" ", row)
		}
		fmt.Println("Archive and updates →", base)
		fmt.Println("Security suites     →", security)
	}
	for _, f := range plan.Files {
		fmt.Println("File:", filepath.Join(s.dir, f.Name))
	}
	if regularFile(state("mirror.list")) {
		fmt.Println("The separate RahKit-only override remains active. Use rahkit mirror reset to clear it.")
	}
	if !strings.EqualFold(ask("Apply system-wide changes? [y/N]"), "y") {
		fmt.Println("Cancelled.")
		return nil
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	if restore {
		return s.restore(plan, path)
	}
	if err = s.apply(ctx, plan); err != nil {
		return err
	}
	fmt.Println("APT update succeeded. Use rahkit mirror restore to undo.")
	return nil
}
