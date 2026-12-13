package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func pullKeys(direct bool, keys ...rune) pullPicker {
	m := newPullPicker(direct)
	for _, code := range keys {
		msg := tea.KeyPressMsg{Code: code}
		if code >= ' ' && code <= '~' {
			msg.Text = string(code)
		}
		model, _ := m.Update(msg)
		m = model.(pullPicker)
	}
	return m
}

func TestPullPicker(t *testing.T) {
	const node = "pasarguard/node:latest"
	const nginx = "nginx:latest"
	for _, tc := range []struct {
		name  string
		m     pullPicker
		input string
		want  []string
	}{
		{"default", pullKeys(false, tea.KeyEnter), "", []string{node}},
		{"jump", pullKeys(true, '2', tea.KeyEnter), "", []string{"--direct", nginx}},
		{"batch", pullKeys(false, ' ', tea.KeyDown, ' ', 'd', tea.KeyDown, tea.KeyEnter), "", []string{"--direct", node, nginx}},
		{"uncheck", pullKeys(true, ' ', ' ', '2', 'd', tea.KeyEnter), "", []string{nginx}},
		{"custom", pullKeys(false, 'c'), "example.org/app:dev redis:7", []string{"example.org/app:dev", "redis:7"}},
		{"combine", pullKeys(false, ' ', '1', '1', tea.KeyEnter), "--direct " + node + " " + nginx, []string{"--direct", node, nginx}},
		{"back", pullKeys(true, ' ', '0', tea.KeyEnter), "", nil},
		{"cancel", pullKeys(false, ' ', tea.KeyEscape), "", nil},
		{"blank", pullKeys(false, ' ', 'c'), "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.m.View()
			got, err := tc.m.arguments(func(string) string { return tc.input })
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, %v, want %v", got, err, tc.want)
			}
		})
	}
}

func TestPullPickerView(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := pullKeys(false, ' ', 'd')
	content := m.View().Content
	for _, part := range []string{"Direct", "1 checked", "[✓] pasarguard/node:latest", "nginx:latest", "c custom"} {
		if !strings.Contains(content, part) {
			t.Fatalf("missing %q in %s", part, content)
		}
	}
}

func TestPullPickerCompose(t *testing.T) {
	dir := t.TempDir()
	fake := `#!/bin/sh
[ "$#" = 5 ] && [ "$1" = compose ] && [ "$2" = -f ] && [ "$3" = "/srv/my app/compose.yml" ] && [ "$4" = config ] && [ "$5" = --images ] || exit 1
echo nginx:latest
echo redis:7
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	m := pullKeys(false, '2', ' ', 'c')
	got, err := m.arguments(func(string) string { return "-f /srv/my app/compose.yml" })
	if err != nil || !slices.Equal(got, []string{"nginx:latest", "redis:7"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, invalid := range []string{"--direct", "-f", "--bad"} {
		if _, err := m.arguments(func(string) string { return invalid }); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}
