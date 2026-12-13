package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func answers(t *testing.T, inputs ...string) func(string) string {
	t.Helper()
	return func(prompt string) string {
		t.Helper()
		if len(inputs) == 0 {
			t.Fatalf("unexpected prompt %q", prompt)
		}
		value := inputs[0]
		inputs = inputs[1:]
		return value
	}
}

func TestSaveArchiveMenu(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	fixtureFile(t, filepath.Join(dir, "images.tar.gz"))
	fixtureFile(t, filepath.Join(dir, "images-2.tar.gz.sha256"))
	for _, tc := range []struct {
		input []string
		want  string
	}{
		{[]string{""}, "images-3.tar.gz"},
		{[]string{"images.tar.gz", "images-2.tar.gz", "bad/folder/foo", "~", "my backup"}, "my backup.tar.gz"},
		{[]string{"~/backup.tar.gz"}, "backup.tar.gz"},
		{[]string{filepath.Join(dir, "custom.tar.gz")}, "custom.tar.gz"},
	} {
		path, err := saveArchiveMenu(".tar.gz", answers(t, tc.input...))
		if err != nil || path != filepath.Join(dir, tc.want) {
			t.Fatalf("%v got %q %v", tc.input, path, err)
		}
		expectFile(t, path, false)
	}
	path, err := saveArchiveMenu(".tar", answers(t, "0"))
	if err != nil || path != "" {
		t.Fatal(path, err)
	}
}

func TestExistingArchiveMenu(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	path := filepath.Join(dir, "app.tar")
	fixtureFile(t, path)
	fixtureFile(t, path+".sha256")
	fixtureFile(t, filepath.Join(dir, "incomplete.tar"))
	got := existingArchive(answers(t, "~/missing.tar", "~/incomplete.tar", "~/app.tar.sha256", "~/app.tar"))
	if got != path {
		t.Fatal(got)
	}
	if existingArchive(answers(t, "")) != "" {
		t.Error("blank should cancel")
	}
}

func TestArchiveMenus(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir)
	docker := `#!/bin/sh
[ "$1 $2" = "image ls" ] || exit 1
echo '<none>:<none>'
echo example:v1
echo example:v1
echo example:v2
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(docker), 0700); err != nil {
		t.Fatal(err)
	}
	got, err := archiveMenu("export", false, false, answers(t, "2", ""))
	if err != nil || !slices.Equal(got, []string{"export", filepath.Join(dir, "images.tar.gz"), "example:v2"}) {
		t.Fatal(got, err)
	}
	got, err = archiveMenu("fetch", false, true, answers(t, "linux/arm64", "5", "backup"))
	if err != nil || !slices.Equal(got, []string{"fetch", "--direct", "--platform=linux/arm64", filepath.Join(dir, "backup.tar"), "nginx:latest"}) {
		t.Fatal(got, err)
	}
	got, err = archiveMenu("export", false, false, answers(t, "0"))
	if err != nil || len(got) != 0 {
		t.Fatal("cancel", got, err)
	}
}
