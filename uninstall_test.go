package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
}

func expectFile(t *testing.T, path string, want bool) {
	t.Helper()
	_, err := os.Lstat(path)
	if (want && err != nil) || (!want && !os.IsNotExist(err)) {
		t.Fatalf("%s expected present=%t, got %v", path, want, err)
	}
}

func isolatedInstall(t *testing.T, global bool) string {
	t.Helper()
	base := t.TempDir()
	oldHome, oldState := home, stateRoot
	t.Cleanup(func() { home, stateRoot = oldHome, oldState })
	home = filepath.Join(base, "portable")
	stateRoot = ""
	if global {
		home = filepath.Join(base, "lib", "rahKit", version)
		stateRoot = filepath.Join(base, "account", "rahKit", "state")
		fixtureFile(t, local(".global"))
		if err := os.Mkdir(filepath.Join(base, "bin"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(local("rahkit"), filepath.Join(base, "bin", "rahKit")); err != nil {
			t.Fatal(err)
		}
	} else {
		fixtureFile(t, local(".portable"))
	}
	for _, f := range []string{"rahkit", "docker.sh", "bin/xray", "bin/crane", "licenses/ui.txt", "README.md"} {
		fixtureFile(t, local(f))
	}
	for _, f := range []string{"profiles/main.json", "selected", "xray.log", "mirror.list", "active.json", "pid"} {
		fixtureFile(t, state(f))
	}
	return base
}

func TestUninstallModes(t *testing.T) {
	for _, global := range []bool{false, true} {
		for _, mode := range []string{"--keep", "--purge"} {
			t.Run(map[bool]string{true: "global", false: "portable"}[global]+mode, func(t *testing.T) {
				base := isolatedInstall(t, global)
				archive := local("app.tar.gz")
				fixtureFile(t, archive)
				other := filepath.Join(base, "other", "rahKit", "state", "profiles", "main.json")
				fixtureFile(t, other)
				if global {
					old := filepath.Join(base, "lib", "rahKit", "v0.2.0")
					fixtureFile(t, filepath.Join(old, ".global"))
					fixtureFile(t, filepath.Join(old, "bin/xray"))
					if !ownedXray(filepath.Join(old, "bin/xray")) {
						t.Fatal("upgrade lost track of Xray")
					}
					fixtureFile(t, filepath.Join(base, "lib", "rahKit", "v3.0.0", "rahkit"))
				}
				keep := mode == "--keep"
				confirm := "PURGE\n"
				if keep {
					confirm = "UNINSTALL\n"
				}
				removed, err := uninstall([]string{mode}, bufio.NewReader(strings.NewReader(confirm)))
				if err != nil || !removed {
					t.Fatal(removed, err)
				}
				for _, path := range []string{archive, other} {
					expectFile(t, path, true)
				}
				for _, path := range []string{local("rahkit"), local("bin"), local("licenses"), state("active.json"), state("pid")} {
					expectFile(t, path, false)
				}
				for _, path := range []string{state(""), state("profiles/main.json"), state("xray.log"), state("mirror.list"), state("selected")} {
					expectFile(t, path, keep)
				}
				if global {
					expectFile(t, filepath.Join(base, "bin", "rahKit"), false)
					expectFile(t, filepath.Join(base, "lib", "rahKit", "v0.2.0"), false)
					expectFile(t, filepath.Join(base, "lib", "rahKit", "v3.0.0", "rahkit"), true)
				}
			})
		}
	}
}

func TestUninstallCancellation(t *testing.T) {
	isolatedInstall(t, false)
	for _, input := range []string{"", "no\n", "UNINSTALL\n", "PURGE"} {
		removed, err := uninstall([]string{"--purge"}, bufio.NewReader(strings.NewReader(input)))
		if removed || err != nil {
			t.Fatal(removed, err)
		}
		expectFile(t, local("rahkit"), true)
		expectFile(t, state("profiles/main.json"), true)
		expectFile(t, state("active.json"), true)
	}
	if err := os.Remove(local(".portable")); err != nil {
		t.Fatal(err)
	}
	if _, err := planRemoval(); err == nil {
		t.Fatal("accepted unmanaged directory")
	}
}
func TestUninstallRejectsRedirect(t *testing.T) {
	base := isolatedInstall(t, true)
	if err := os.Rename(local("bin"), local("real")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(local("real"), local("bin")); err != nil {
		t.Fatal(err)
	}
	if _, err := planRemoval(); err == nil {
		t.Fatal("followed symlink directory")
	}
	if err := os.Remove(local("bin")); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "bin", "rahKit")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	fixtureFile(t, link)
	if _, err := planRemoval(); err == nil {
		t.Fatal("accepted foreign command")
	}
	expectFile(t, link, true)
}
