package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const latestReleaseURL = "https://api.github.com/repos/mojtabaesl/rahKit/releases/latest"
const releaseBase = "https://github.com/mojtabaesl/rahKit/releases/download/"

type githubRelease struct {
	Tag        string `json:"tag_name"`
	Draft      bool
	Prerelease bool
	Assets     []struct{ Name, Digest string }
}

func versionParts(tag string) ([]int, error) {
	if !releaseName.MatchString(tag) {
		return nil, errors.New("expected a stable vX.Y.Z release")
	}
	var parts []int
	for _, part := range strings.Split(tag[1:], ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, err
		}
		parts = append(parts, n)
	}
	return parts, nil
}

func updateDownload(url string, proxy bool) ([]byte, error) {
	c := exec.Command("curl", "-q", "-fsSL", "--proto", "=https", "--proto-redir", "=https", "--connect-timeout", "10", "--max-time", "45", "--max-filesize", "2097152", url)
	route(c, proxy)
	c.Stderr = os.Stderr
	return c.Output()
}

func update(args []string, reader *bufio.Reader) (bool, error) {
	check, proxy := false, ready()
	for _, arg := range args {
		switch arg {
		case "--check":
			check = true
		case "--direct":
			proxy = false
		default:
			return false, errors.New("usage: rahkit update [--check] [--direct]")
		}
	}
	return runUpdate(check, proxy, reader)
}

func runUpdate(check, proxy bool, reader *bufio.Reader) (bool, error) {
	connection := "direct"
	if proxy {
		connection = "Xray"
	}
	fmt.Printf("Checking GitHub for updates (%s)…\n", connection)
	data, err := updateDownload(latestReleaseURL, proxy)
	if err != nil {
		return false, fmt.Errorf("cannot check GitHub releases. Check connectivity or use manual transfer: %w", err)
	}
	var rel githubRelease
	if err = json.Unmarshal(data, &rel); err != nil || rel.Draft || rel.Prerelease {
		return false, errors.New("invalid GitHub release response")
	}
	latest, err := versionParts(rel.Tag)
	if err != nil {
		return false, err
	}
	current, err := versionParts(version)
	if err != nil {
		return false, err
	}
	fmt.Printf("Installed %s   Latest %s\n", version, rel.Tag)
	if slices.Compare(latest, current) <= 0 {
		fmt.Println("No newer stable release available.")
		return false, nil
	}
	if check {
		return false, nil
	}
	if stateRoot == "" {
		return false, errors.New("portable copy detected. Extract the latest bundle into a new folder and transfer your state directory with Xray stopped")
	}
	prefix := filepath.Dir(filepath.Dir(filepath.Dir(home)))
	link := filepath.Join(prefix, "bin", "rahkit")
	if target, e := os.Readlink(link); e != nil || target != local("rahkit") || home != filepath.Join(prefix, "lib", "rahKit", version) || !regularFile(local(".global")) {
		return false, errors.New("this copy is not the active global installation. Reopen rahkit and try again")
	}
	var digest string
	for _, asset := range rel.Assets {
		if asset.Name == "install.sh" {
			digest = asset.Digest
		}
	}
	if digest == "" {
		return false, errors.New("missing GitHub installer checksum")
	}
	fmt.Printf("Install RahKit %s for all users? Profiles will be kept. [y/N] ", rel.Tag)
	answer, err := reader.ReadString('\n')
	if err != nil || !slices.Contains([]string{"y", "yes"}, strings.ToLower(strings.TrimSpace(answer))) {
		fmt.Println("Cancelled.")
		return false, nil
	}
	// Pin the installer to the confirmed tag even if latest changes during the prompt.
	script, err := updateDownload(releaseBase+rel.Tag+"/install.sh", proxy)
	if err != nil {
		return false, fmt.Errorf("download installer: %w", err)
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(script)) != digest {
		return false, errors.New("installer checksum mismatch. Nothing installed")
	}
	// The verified release installer checks the architecture-specific bundle.
	cmd := exec.Command("bash", "-s")
	route(cmd, proxy)
	cmd.Env = append(cmd.Env, "RAHKIT_PREFIX="+prefix)
	cmd.Stdin = strings.NewReader(string(script))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err = cmd.Run(); err != nil {
		return false, fmt.Errorf("update failed: %w", err)
	}
	if target, e := os.Readlink(link); e != nil || target != filepath.Join(prefix, "lib", "rahKit", rel.Tag, "rahkit") {
		return false, errors.New("could not verify the updated command. Check rahkit --version")
	}
	fmt.Println("Run rahkit again to open the updated menu.")
	if ready() {
		fmt.Println("Xray is still running. Use rahkit stop and rahkit start to switch versions when convenient.")
	}
	return true, nil
}
