package main

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestProxyFeedback(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	running := proxySnapshot{pid: 1284, active: "main", selected: "backup", http: true, socks: true}
	title, details := running.header()
	if !running.ready() || !strings.Contains(title, "main") || !strings.Contains(details, httpAddr) {
		t.Fatal(title, details)
	}
	for _, width := range []int{0, 44, 80} {
		text := proxyText(proxyPanel("✓ Proxy started", running.details(), width))
		for _, want := range []string{"Proxy started", "main", "1284", httpProxy, "socks5h://" + socksAddr, "rahkit doctor"} {
			if !strings.Contains(text, want) {
				t.Fatalf("missing %q in %s", want, text)
			}
		}
		if strings.Contains(text, "\033") || strings.Contains(text, "backup") {
			t.Fatal(text)
		}
		for _, line := range strings.Split(text, "\n") {
			if width != 0 && ansi.StringWidth(line) > width {
				t.Fatalf("overflow %q", line)
			}
		}
		if width == 80 {
			t.Log("\n" + text)
		}
	}
	title, lines := running.stoppedResult()
	stopped := proxyText(proxyPanel(title, lines, 80))
	t.Log("\n" + stopped)
	for _, want := range []string{"Proxy stopped", "main", "1284", "backup", "rahkit start"} {
		if !strings.Contains(stopped, want) {
			t.Fatalf("missing %q in %s", want, stopped)
		}
	}
	if strings.Contains(stopped, httpAddr) || strings.Contains(stopped, socksAddr) {
		t.Fatal(stopped)
	}
	running.socks = false
	title, _ = running.header()
	if running.ready() || !strings.Contains(title, "not ready") || !strings.Contains(strings.Join(running.details(), "\n"), "unavailable") {
		t.Fatal(title)
	}
}

func TestProxyAlreadyStopped(t *testing.T) {
	testHome(t)
	for key, value := range map[string]string{"pid": "0", "active": "old", "selected": "main", "active.json": "private"} {
		if err := os.WriteFile(state(key), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := inspectProxy()
	title, lines := s.stoppedResult()
	if s.ready() || !strings.Contains(title, "already stopped") || !strings.Contains(strings.Join(lines, "\n"), "main") {
		t.Fatal(title, lines)
	}
	if err := changeProxy("stop", ""); err != nil {
		t.Fatal(err)
	}
	if read(state("selected")) != "main" || read(state("active")) != "" {
		t.Fatal("unexpected saved state")
	}
	if err := changeProxy("start", ""); err == nil || !strings.Contains(err.Error(), "profile not found") {
		t.Fatal(err)
	}
}
