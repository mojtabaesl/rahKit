package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Menu input isn't expanded by a shell. Expand only the user's home shortcut.
func menuPath(s string) string {
	if s == "~" || strings.HasPrefix(s, "~/") {
		if dir, err := os.UserHomeDir(); err == nil {
			return filepath.Join(dir, s[1:])
		}
	}
	return s
}

func localImages() ([]option, error) {
	c := exec.Command("docker", "image", "ls", "--format", "{{.Repository}}:{{.Tag}}")
	c.Stderr = os.Stderr
	out, err := c.Output()
	if err != nil {
		return nil, fmt.Errorf("cannot list local images. Check that Docker is running and you can run docker image ls: %w", err)
	}
	var items []option
	seen := map[string]bool{}
	for _, ref := range strings.Fields(string(out)) {
		if strings.Contains(ref, "<none>") || seen[ref] {
			continue
		}
		seen[ref] = true
		items = append(items, option{strconv.Itoa(len(items) + 1), "", ref, "Press Enter for this image or Space to select several."})
	}
	if len(items) == 0 {
		return nil, errors.New("no tagged Docker images found. Pull images with option 7 or tag an existing image first")
	}
	items[0].group = "Images on this VPS"
	return append(items, option{strconv.Itoa(len(items) + 1), "Other", "Enter image names or a Compose file", "Use images already stored in Docker."}, option{"0", "", "Back", "Cancel the export."}), nil
}

func archivePlatform(tty bool, ask func(string) string) (string, error) {
	options := []option{
		{"1", "", "AMD64  ·  Intel or AMD", "Choose this if uname -m on the receiving VPS shows x86_64."},
		{"2", "", "ARM64  ·  ARM", "Choose this if uname -m on the receiving VPS shows aarch64."},
		{"0", "", "Back", "Cancel the download."},
	}
	if !tty {
		return ask("Receiving VPS platform (linux/amd64 or linux/arm64, Enter cancels)"), nil
	}
	index := 0
	if runtime.GOARCH == "arm64" {
		index = 1
	}
	i, err := choose("Which CPU does the receiving VPS use?", options, index)
	if err != nil || i < 0 || i == 2 {
		return "", err
	}
	return []string{"linux/amd64", "linux/arm64"}[i], nil
}

func saveArchiveMenu(ext string, ask func(string) string) (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	suggested := filepath.Join(homeDir, "images"+ext)
	for n := 2; ; n++ {
		err := freeArchive(suggested)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			return "", err
		}
		suggested = filepath.Join(homeDir, fmt.Sprintf("images-%d%s", n, ext))
	}
	fmt.Printf("\n  Where should RahKit save the images on this VPS?\n\n    Image file     %s\n    Checksum       %s.sha256\n\n", suggested, suggested)
	fmt.Printf("  Press Enter to create these files. Existing files are kept.\n  Or type a new filename (backup%s) or full path (/tmp/backup%s).\n  A filename alone saves in %s. Type 0 to cancel.\n\n", ext, ext, homeDir)
	for {
		path := ask("Save as [Enter for suggested files]")
		if path == "0" {
			return "", nil
		}
		if path == "" {
			return suggested, freeArchive(suggested)
		}
		path = menuPath(path)
		if !filepath.IsAbs(path) {
			path = filepath.Join(homeDir, path)
		}
		if info, e := os.Stat(path); e == nil && info.IsDir() {
			fmt.Println("  Include a filename, for example", filepath.Join(path, "backup"+ext))
			continue
		}
		if !strings.HasSuffix(path, ext) {
			if strings.HasSuffix(path, ".tar") || strings.HasSuffix(path, ".tar.gz") || strings.HasSuffix(path, ".sha256") {
				fmt.Println("  Choose a name ending in", ext)
				continue
			}
			path += ext
		}
		if info, e := os.Stat(filepath.Dir(path)); e != nil || !info.IsDir() {
			fmt.Println("  Choose an existing folder. Could not open", filepath.Dir(path))
			continue
		}
		if err := freeArchive(path); err != nil {
			fmt.Println(" ", err, "— choose another filename.")
			continue
		}
		return path, nil
	}
}

func archiveMenu(action string, tty, direct bool, ask func(string) string) ([]string, error) {
	m := newPullPicker(false)
	m.archive = action
	args := []string{action}
	ext := ".tar.gz"
	if action == "export" {
		items, err := localImages()
		if err != nil {
			return nil, err
		}
		m.items = items
	} else {
		ext = ".tar"
		platform, err := archivePlatform(tty, ask)
		if err != nil || platform == "" {
			return nil, err
		}
		if direct {
			args = append(args, "--direct")
		}
		args = append(args, "--platform="+platform)
	}
	refs, err := m.selectImages(tty, ask)
	if err != nil || len(refs) == 0 {
		return nil, err
	}
	fmt.Println("  Selected images")
	for _, ref := range refs {
		fmt.Println("   •", ref)
	}
	path, err := saveArchiveMenu(ext, ask)
	if err != nil || path == "" {
		return nil, err
	}
	return append(append(args, path), refs...), nil
}

func existingArchive(ask func(string) string) string {
	for {
		path := menuPath(ask(`Which image file do you want to use?
    Type images.tar.gz for a file in your home folder, or a full path
    such as /tmp/images.tar.
    Keep the matching .sha256 file beside it. RahKit checks it automatically.
    Leave this blank to cancel.

    Image file`))
		if path == "" {
			return ""
		}
		if filepath.Base(path) == path {
			path = menuPath("~/" + path)
		}
		if strings.HasSuffix(path, ".sha256") {
			fmt.Println("  Select the image file without the .sha256 ending.")
			continue
		}
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			fmt.Println("  Cannot find an image file at", path)
			continue
		}
		if info, err := os.Stat(path + ".sha256"); err != nil || !info.Mode().IsRegular() {
			fmt.Println("  Copy the matching checksum here first:", path+".sha256")
			continue
		}
		return path
	}
}
