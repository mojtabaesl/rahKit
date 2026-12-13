package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var noble = repository{"ubuntu", "noble", "amd64"}

const exampleMirror = "https://mirror.example/ubuntu"
const exampleSecurity = "https://security.ubuntu.com/ubuntu"

func TestLegacyAPT(t *testing.T) {
	raw := `# deb http://archive.ubuntu.com/ubuntu noble main
deb [arch=amd64 signed-by=/usr/share/keyrings/ubuntu.gpg] http://us.archive.ubuntu.com/ubuntu/ noble main universe # keep me
deb-src  https://archive.ubuntu.com/ubuntu noble-updates main
deb http://security.ubuntu.com/ubuntu noble-security main
deb http://archive.ubuntu.com/ubuntu jammy main
deb https://download.docker.com/linux/ubuntu noble stable
deb https://ppa.launchpadcontent.net/test/pkg/ubuntu noble main
`
	e := noble.editor(exampleMirror, exampleSecurity, "")
	got := e.rewrite("sources.list", raw)
	want := strings.NewReplacer("http://us.archive.ubuntu.com/ubuntu/", exampleMirror, "https://archive.ubuntu.com/ubuntu noble-updates", exampleMirror+" noble-updates", "http://security.ubuntu.com/ubuntu", exampleSecurity).Replace(raw)
	if got != want || !e.mainFound {
		t.Fatal(got)
	}
}

func TestDeb822APT(t *testing.T) {
	raw := `Types: deb deb-src
URIs: http://deb.debian.org/debian
Suites: bookworm bookworm-updates bookworm-security
Components: main non-free-firmware
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg
`
	untouched := `
# user's repo
Types: deb
URIs: https://download.docker.com/linux/debian
Suites: bookworm
Components: stable

Types: deb
Enabled: no
URIs: http://deb.debian.org/debian
Suites: bookworm
Components: main
`
	r := repository{"debian", "bookworm", "arm64"}
	main := "https://mirror.example/debian"
	sec := "https://deb.debian.org/debian-security"
	e := r.editor(main, sec, "")
	got := e.rewrite("debian.sources", raw+untouched)
	if !strings.HasSuffix(got, untouched) || strings.Count(got, "Signed-By:") != 2 ||
		!strings.Contains(got, "URIs: "+main+"\nSuites: bookworm bookworm-updates\n") ||
		!strings.Contains(got, "URIs: "+sec+"\nSuites: bookworm-security\n") {
		t.Fatal(got)
	}
	base, _ := r.official()
	reverted := r.editor(base, sec, main).rewrite("debian.sources", got)
	if strings.Contains(reverted, main) || !strings.Contains(reverted, base) {
		t.Fatal(reverted)
	}
}

func testSystem(t *testing.T) aptSystem {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sources.list.d"), 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"sources.list":                  "deb http://archive.ubuntu.com/ubuntu noble main\n",
		"sources.list.d/ubuntu.sources": "Types: deb\nURIs: http://archive.ubuntu.com/ubuntu\nSuites: noble-updates noble-security\nComponents: main\n",
		"sources.list.d/docker.list":    "deb https://download.docker.com/linux/ubuntu noble stable\n",
	}
	for path, body := range files {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	s := aptSystem{noble, dir, func(context.Context) error { return nil }}
	lock, err := s.lock()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Close() })
	return s
}
func planForTest(t *testing.T, s aptSystem) aptBackup {
	t.Helper()
	plan, _, err := s.inspect(exampleMirror, exampleSecurity, "")
	if err != nil || len(plan.Files) != 2 {
		t.Fatal(plan, err)
	}
	return plan
}
func assertSources(t *testing.T, s aptSystem, b aptBackup, changed bool) {
	t.Helper()
	for _, f := range b.Files {
		want := f.Before
		if changed {
			want = f.After
		}
		target := filepath.Join(s.dir, f.Name)
		data, err := os.ReadFile(target)
		if err != nil || string(data) != want {
			t.Fatalf("%s: %v %s", target, err, data)
		}
		info, _ := os.Stat(target)
		if info.Mode().Perm() != 0644 {
			t.Fatal(info.Mode())
		}
	}
	if read(filepath.Join(s.dir, "sources.list.d/docker.list")) != "deb https://download.docker.com/linux/ubuntu noble stable" {
		t.Fatal("third-party entry modified")
	}
}
func TestAPTApplyRestore(t *testing.T) {
	s := testSystem(t)
	b := planForTest(t, s)
	checked := false
	s.update = func(context.Context) error { assertSources(t, s, b, true); checked = true; return nil }
	if err := s.apply(context.Background(), b); err != nil || !checked {
		t.Fatal(err)
	}
	backup, path, err := s.latest()
	if err != nil || path == "" {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	if err = s.restore(backup, path); err != nil {
		t.Fatal(err)
	}
	assertSources(t, s, b, false)
	if _, path, _ = s.latest(); path != "" {
		t.Fatal("restored snapshot still active")
	}
}
func TestAPTRollback(t *testing.T) {
	s := testSystem(t)
	b := planForTest(t, s)
	s.update = func(context.Context) error { return errors.New("apt failure") }
	if err := s.apply(context.Background(), b); err == nil {
		t.Fatal("ignored failed update")
	}
	assertSources(t, s, b, false)
	if _, path, _ := s.latest(); path != "" {
		t.Fatal("failed snapshot still active")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.update = func(context.Context) error { cancel(); return nil }
	if err := s.apply(ctx, b); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	assertSources(t, s, b, false)
}
func TestAPTInterveningEdits(t *testing.T) {
	s := testSystem(t)
	b := planForTest(t, s)
	if err := s.apply(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	_, path, _ := s.latest()
	altered := filepath.Join(s.dir, b.Files[1].Name)
	if err := os.WriteFile(altered, []byte("# manually changed"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := s.restore(b, path); err == nil {
		t.Fatal("overwrote a manual edit")
	}
	if read(altered) != "# manually changed" || read(filepath.Join(s.dir, b.Files[0].Name)) != strings.TrimSpace(b.Files[0].After) {
		t.Fatal("partial restore")
	}
}
func TestAPTRejectSymlinkAndTraversal(t *testing.T) {
	s := testSystem(t)
	b := planForTest(t, s)
	link := filepath.Join(s.dir, b.Files[1].Name)
	if err := os.Rename(link, link+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(link+".old", link); err != nil {
		t.Fatal(err)
	}
	if err := s.apply(context.Background(), b); err == nil {
		t.Fatal("followed symlink")
	}
	assertSources(t, s, b, false)
	if _, err := s.config("sources.list.d/../../etc/passwd"); err == nil {
		t.Fatal("unsafe path")
	}
}

func TestAPTCommandFailure(t *testing.T) {
	s := testSystem(t)
	b := planForTest(t, s)
	bin := t.TempDir()
	script := `#!/bin/sh
printf '%s\n' "$@" > "$TEST_APT_LOG"
exit 100
`
	if err := os.WriteFile(filepath.Join(bin, "apt-get"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	log := filepath.Join(bin, "args")
	t.Setenv("TEST_APT_LOG", log)
	s.update = updateAPT
	if err := s.apply(context.Background(), b); err == nil {
		t.Fatal("expected update failure")
	}
	if args := read(log); !strings.Contains(args, "APT::Update::Error-Mode=any") || !strings.HasSuffix(args, "update") {
		t.Fatal(args)
	}
	assertSources(t, s, b, false)
}
