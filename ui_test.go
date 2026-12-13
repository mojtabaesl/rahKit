package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func press(m picker, code rune) picker {
	msg := tea.KeyPressMsg{Code: code}
	if code >= '0' && code <= '9' {
		msg.Text = string(code)
	}
	updated, _ := m.Update(msg)
	return updated.(picker)
}

func TestMenuKeys(t *testing.T) {
	m := picker{items: actions}
	m = press(m, tea.KeyUp)
	if m.items[m.index].key != "0" {
		t.Fatal("up did not wrap to exit")
	}
	m = press(m, tea.KeyDown)
	if m.index != 0 {
		t.Fatal("down did not wrap")
	}
	m = press(press(m, '1'), '4')
	if m.items[m.index].title != "Connection diagnostics" || m.chosen {
		t.Fatal("two-digit jump")
	}
	if !press(m, tea.KeyEnter).chosen || press(m, tea.KeyEscape).chosen {
		t.Fatal("enter or cancel")
	}
}
func TestMenuSizes(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, size := range [][2]int{{32, 9}, {44, 14}, {80, 24}, {72, 28}, {100, 36}} {
		for i, item := range actions {
			m := picker{width: size[0], height: size[1], items: actions, title: "VPS manager", index: i, summary: "Xray stopped"}
			v := m.View()
			lines := strings.Split(v.Content, "\n")
			if !v.AltScreen || len(lines) > size[1] || strings.Contains(v.Content, "\033") {
				t.Fatalf("bad screen %v", size)
			}
			found := false
			for _, line := range lines {
				if ansi.StringWidth(line) > size[0] {
					t.Fatalf("overflow %v %q", size, line)
				}
				if strings.Contains(line, "❯") && strings.Contains(line, item.title[:3]) {
					found = true
				}
			}
			if !found {
				t.Fatalf("selection %d offscreen %v", i, size)
			}
		}
	}
}
