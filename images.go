package main

import (
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

func imageList(args []string) ([]string, error) {
	if len(args) == 2 && args[0] == "-f" {
		c := exec.Command("docker", "compose", "-f", args[1], "config", "--images")
		c.Stderr = os.Stderr
		out, e := c.Output()
		if e != nil {
			return nil, e
		}
		args = strings.Fields(string(out))
	}
	if len(args) == 0 {
		return nil, errors.New("specify image(s) or -f compose.yml")
	}
	for _, s := range args {
		if s == "" || strings.HasPrefix(s, "-") || strings.ContainsAny(s, "\n\r\t ") {
			return nil, errors.New("invalid image reference")
		}
	}
	return args, nil
}

func checksum(file string) (string, error) {
	f, e := os.Open(file)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func verify(file string) error {
	expected := strings.Fields(read(file + ".sha256"))
	if len(expected) == 0 {
		return errors.New("missing .sha256 file alongside archive")
	}
	hash, e := checksum(file)
	if e != nil {
		return e
	}
	if hash != expected[0] {
		return errors.New("checksum mismatch, transfer the archive again")
	}
	return nil
}
func freeArchive(path string) error {
	for _, name := range []string{path, path + ".sha256"} {
		if _, err := os.Lstat(name); err == nil {
			return &os.PathError{Op: "create", Path: name, Err: os.ErrExist}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func archive(file string, produce func(string) error) error {
	if err := freeArchive(file); err != nil {
		return err
	}
	f, e := os.CreateTemp(filepath.Dir(file), ".archive-*")
	if e != nil {
		return e
	}
	tmp := f.Name()
	f.Close()
	defer os.Remove(tmp)
	if e = produce(tmp); e != nil {
		return e
	}
	h, e := checksum(tmp)
	if e != nil {
		return e
	}
	if e = os.Link(tmp, file); e != nil {
		return e
	}
	if e = save(file+".sha256", []byte(h+"  "+filepath.Base(file)+"\n")); e != nil {
		return e
	}
	fmt.Printf("Saved both files. Copy them together to the receiving VPS.\n  %s\n  %s.sha256\n", file, file)
	return nil
}
func exportDocker(file string, images []string) error {
	return archive(file, func(tmp string) error {
		out, e := os.OpenFile(tmp, os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		gz, _ := gzip.NewWriterLevel(out, gzip.BestSpeed)
		cmd := exec.Command("docker", append([]string{"image", "save"}, images...)...)
		cmd.Stdout = gz
		cmd.Stderr = os.Stderr
		return errors.Join(cmd.Run(), gz.Close(), out.Close())
	})
}
func fetchDocker(tmp string, images []string, platform string, proxy bool) error {
	if platform != "linux/amd64" && platform != "linux/arm64" {
		return errors.New("use linux/amd64 or linux/arm64")
	}
	args := []string{local("bin/crane"), "pull", "--platform", platform}
	args = append(args, images...)
	return runCommand(proxy, append(args, tmp)...)
}

func images(action string, args []string) error {
	proxy := true
	platform := "linux/" + runtime.GOARCH
	for len(args) > 0 {
		switch {
		case args[0] == "--direct":
			proxy = false
		case strings.HasPrefix(args[0], "--platform="):
			platform = strings.TrimPrefix(args[0], "--platform=")
		default:
			goto done
		}
		args = args[1:]
	}
done:
	if action == "import" {
		if len(args) != 1 {
			return errors.New("import ARCHIVE")
		}
		if err := verify(args[0]); err != nil {
			return err
		}
		return runCommand(false, "docker", "image", "load", "-i", args[0])
	}
	if action == "send" {
		if len(args) != 2 {
			return errors.New("send ARCHIVE user@host")
		}
		return send(args[0], args[1])
	}
	var file string
	if action == "fetch" || action == "export" {
		if len(args) < 2 {
			return errors.New("specify output archive and image(s)")
		}
		file, args = args[0], args[1:]
	}
	refs, e := imageList(args)
	if e != nil {
		return e
	}
	switch action {
	case "export":
		return exportDocker(file, refs)
	case "fetch":
		return archive(file, func(tmp string) error { return fetchDocker(tmp, refs, platform, proxy) })
	}
	if _, e = exec.LookPath("docker"); e != nil {
		return e
	}
	var failures []error
	for _, ref := range refs {
		fmt.Println("Pulling", ref, platform)
		if e = pullOne(ref, platform, proxy); e != nil {
			failures = append(failures, fmt.Errorf("%s: %w", ref, e))
		}
	}
	return errors.Join(failures...)
}
func pullOne(ref, platform string, proxy bool) error {
	f, e := os.CreateTemp(state(""), "pull-*.tar")
	if e != nil {
		return e
	}
	f.Close()
	defer os.Remove(f.Name())
	if e = fetchDocker(f.Name(), []string{ref}, platform, proxy); e != nil {
		return e
	}
	return runCommand(false, "docker", "image", "load", "-i", f.Name())
}

// SFTP's reput resumes an interrupted upload. Only simple filenames enter the batch.
func send(file, target string) error {
	if !regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.@-]*$`).MatchString(target) || !regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`).MatchString(filepath.Base(file)) {
		return errors.New("use a simple filename and user@host or SSH alias")
	}
	if e := verify(file); e != nil {
		return e
	}
	base := filepath.Base(file)
	cmd := exec.Command("sftp", "-b", "-", target)
	cmd.Dir = filepath.Dir(file)
	cmd.Stdin = strings.NewReader("reput " + base + "\nput " + base + ".sha256\n")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
