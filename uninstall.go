package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

var removalOptions = []option{
	{"1", "", "Uninstall • keep data", "Keep profiles, settings and logs for a future install."},
	{"2", "", "Complete uninstall", "Also delete this account’s profiles, settings and logs."},
	{"0", "", "Cancel", "Keep the program and data unchanged."},
}

var releaseName = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

func regularFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

// Upgrading the global link does not change the path of a running Xray.
// pid also verifies the exact active configuration path for this account.
func ownedXray(bin string) bool {
	if bin == local("bin/xray") {
		return true
	}
	if stateRoot == "" {
		return false
	}
	dir := filepath.Dir(filepath.Dir(bin))
	return filepath.Dir(dir) == filepath.Dir(home) && releaseName.MatchString(filepath.Base(dir)) &&
		bin == filepath.Join(dir, "bin", "xray") && regularFile(filepath.Join(dir, ".global"))
}

type removalPlan struct {
	link    string
	bundles []string
	sudo    bool
}

func checkDirs(paths ...string) error {
	for _, path := range paths {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("expected a real directory at %s", path)
		}
	}
	return nil
}

func planRemoval() (removalPlan, error) {
	var plan removalPlan
	if stateRoot == "" {
		if !regularFile(local(".portable")) {
			return plan, errors.New("unrecognized portable installation, refusing to remove files")
		}
		plan.bundles = []string{home}
	} else {
		base := filepath.Dir(home)
		lib := filepath.Dir(base)
		prefix := filepath.Dir(lib)
		if filepath.Base(lib) != "lib" || filepath.Base(base) != "rahKit" || filepath.Base(home) != version || !regularFile(local(".global")) {
			return plan, errors.New("unrecognized global installation")
		}
		plan.link = filepath.Join(prefix, "bin", "rahkit")
		target, err := os.Readlink(plan.link)
		if err != nil || target != local("rahkit") {
			return plan, fmt.Errorf("expected %s to point to this release, refusing removal", plan.link)
		}
		plan.sudo = prefix == "/usr/local" && os.Geteuid() != 0
		entries, err := os.ReadDir(base)
		if err != nil {
			return plan, err
		}
		for _, entry := range entries {
			dir := filepath.Join(base, entry.Name())
			if entry.IsDir() && releaseName.MatchString(entry.Name()) && regularFile(filepath.Join(dir, ".global")) {
				plan.bundles = append(plan.bundles, dir)
			}
		}
	}
	for _, dir := range plan.bundles {
		if err := checkDirs(filepath.Join(dir, "bin"), filepath.Join(dir, "licenses")); err != nil {
			return plan, err
		}
	}
	return plan, checkDirs(filepath.Dir(state("")), state(""), state("profiles"))
}

// Only remove known files. Never recursively delete an install or state folder.
func (p removalPlan) remove() error {
	var files, dirs []string
	for _, dir := range p.bundles {
		for _, name := range []string{"bin/crane", "bin/xray", "licenses/ui.txt", "licenses/crane.txt", "licenses/Xray.txt", "README.md", "docker.sh", "rahkit", ".portable", ".global"} {
			path := filepath.Join(dir, name)
			if regularFile(path) {
				files = append(files, path)
			}
		}
		dirs = append(dirs, filepath.Join(dir, "bin"), filepath.Join(dir, "licenses"), dir)
	}
	if p.link != "" {
		if target, err := os.Readlink(p.link); err != nil || target != local("rahkit") {
			return errors.New("global command changed, refusing removal")
		}
		files = append(files, p.link)
		dirs = append(dirs, filepath.Dir(home))
	}
	if p.sudo {
		if err := runCommand(false, append([]string{"sudo", "/usr/bin/rm", "-f", "--"}, files...)...); err != nil {
			return err
		}
		// GNU rmdir skips directories containing user files.
		var existing []string
		for _, dir := range dirs {
			if _, err := os.Lstat(dir); err == nil {
				existing = append(existing, dir)
			}
		}
		if len(existing) > 0 {
			return runCommand(false, append([]string{"sudo", "/usr/bin/rmdir", "--ignore-fail-on-non-empty", "--"}, existing...)...)
		}
		return nil
	}
	for _, path := range files {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	for _, dir := range dirs {
		if err := removeEmpty(dir); err != nil {
			return err
		}
	}
	return nil
}

func removeEmpty(dir string) error {
	err := syscall.Rmdir(dir)
	if errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.ENOENT) {
		return nil
	}
	return err
}

func purgeState() error {
	entries, err := os.ReadDir(state("profiles"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, f := range entries {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		path, e := profile(strings.TrimSuffix(f.Name(), ".json"))
		if e == nil && regularFile(path) {
			if err = os.Remove(path); err != nil {
				return err
			}
		}
	}
	for _, name := range []string{"selected", "active", "active.json", "pid", "mirror.list", "xray.log", "lock"} {
		path := state(name)
		if regularFile(path) {
			if err = os.Remove(path); err != nil {
				return err
			}
		}
	}
	if err = removeEmpty(state("profiles")); err != nil {
		return err
	}
	return removeEmpty(state(""))
}

func uninstall(args []string, reader *bufio.Reader) (bool, error) {
	if len(args) > 1 || len(args) == 1 && args[0] != "--purge" && args[0] != "--keep" {
		return false, errors.New("usage: rahkit uninstall [--keep | --purge]")
	}
	plan, err := planRemoval()
	if err != nil {
		return false, err
	}
	ask := func(prompt string) string {
		fmt.Print(prompt)
		line, e := reader.ReadString('\n')
		if e != nil {
			return ""
		}
		return strings.TrimSpace(line)
	}
	purge := false
	if len(args) == 1 {
		purge = args[0] == "--purge"
	} else if interactive() {
		i, e := choose("Uninstall", removalOptions, 0)
		if e != nil || i < 0 || i == 2 {
			return false, e
		}
		purge = i == 1
	} else {
		fmt.Println("1  Uninstall and keep data\n2  Complete uninstall\n0  Cancel")
		switch ask("Choose > ") {
		case "1":
		case "2":
			purge = true
		default:
			return false, nil
		}
	}
	if plan.link != "" {
		fmt.Println("Remove the global command and managed releases for ALL users. Other accounts’ data stays in place.")
	} else {
		fmt.Println("Remove this portable copy from", home)
	}
	fmt.Println("Stop this account’s RahKit proxy. Keep Docker, images and exported archives.")
	token := "UNINSTALL"
	if purge {
		token = "PURGE"
		fmt.Println("Permanently delete this account’s profiles, settings and logs in", state(""))
	} else {
		fmt.Println("Keep profiles, settings and logs in", state(""))
	}
	if ask("Type "+token+" to confirm > ") != token {
		fmt.Println("Cancelled.")
		return false, nil
	}
	if plan.sudo {
		cmd := exec.Command("sudo", "-v")
		cmd.Stdin = os.Stdin
		cmd.Stderr = os.Stderr
		if err = cmd.Run(); err != nil {
			return false, err
		}
	}
	lock, err := lockState()
	if err != nil {
		return false, err
	}
	defer lock.Close()
	if err = stop(); err != nil {
		return false, err
	}
	if err = plan.remove(); err != nil {
		return false, err
	}
	if purge {
		if err = purgeState(); err != nil {
			return true, fmt.Errorf("program removed, data cleanup incomplete: %w", err)
		}
		if plan.link == "" {
			if err = removeEmpty(home); err != nil {
				return true, err
			}
		}
	}
	fmt.Println("RahKit uninstalled.")
	return true, nil
}
