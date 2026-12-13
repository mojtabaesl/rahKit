package main

import (
	"fmt"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

type proxySnapshot struct {
	pid              int
	active, selected string
	http, socks      bool
}

func inspectProxy() proxySnapshot {
	s := proxySnapshot{pid: pid(), selected: read(state("selected"))}
	if s.pid != 0 {
		s.active = read(state("active"))
		s.http = listening(httpAddr)
		s.socks = listening(socksAddr)
	}
	return s
}

func (s proxySnapshot) ready() bool { return s.pid != 0 && s.http && s.socks }

func (s proxySnapshot) header() (string, string) {
	if s.pid == 0 {
		return amber.Render("○ Proxy stopped"), dim.Render("Selected profile  ") + fallback(s.selected, "none")
	}
	name := fallback(s.active, "unknown")
	if !s.ready() {
		return amber.Render("◐ Proxy not ready") + " · " + name, dim.Render("Check the local ports with rahkit status")
	}
	return green.Render("● Proxy running") + " · " + name, dim.Render("HTTP  ") + httpAddr + dim.Render("    SOCKS5  ") + socksAddr
}

func proxyText(text string) string {
	if _, off := os.LookupEnv("NO_COLOR"); off || !interactive() {
		return ansi.Strip(text)
	}
	return text
}

func proxyPanel(title string, lines []string, width int) string {
	body := title + "\n\n" + strings.Join(lines, "\n")
	if width < 44 {
		return body
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#436088")).Padding(0, 1).Width(min(width-2, 68)).Render(body)
}

func showProxy(title string, lines ...string) {
	width := 0
	if interactive() {
		width, _, _ = term.GetSize(os.Stdout.Fd())
	}
	fmt.Println(proxyText(proxyPanel(title, lines, width)))
}

func (s proxySnapshot) details() []string {
	if s.pid == 0 {
		if s.selected == "" {
			return []string{"No profile selected. Add one with option 1 or rahkit add main."}
		}
		return []string{dim.Render("Selected profile   ") + s.selected, "Start with option 2 or rahkit start."}
	}
	endpoint := func(addr string, ok bool) string {
		if ok {
			return green.Render("✓ ") + addr
		}
		return amber.Render("✕ ") + addr + "  unavailable"
	}
	lines := []string{
		dim.Render("Active profile   ") + cyan.Render(fallback(s.active, "unknown")),
		dim.Render("Xray PID         ") + fmt.Sprint(s.pid),
		dim.Render("HTTP             ") + endpoint(httpProxy, s.http),
		dim.Render("SOCKS5           ") + endpoint("socks5h://"+socksAddr, s.socks),
		"",
	}
	if s.ready() {
		return append(lines, "Both local ports are ready.", "Test internet access with option 14 or rahkit doctor.")
	}
	return append(lines, "Xray is running but a local port is unavailable.", "Check the private log at "+state("xray.log"))
}

func (s proxySnapshot) stoppedResult() (string, []string) {
	next := proxySnapshot{selected: s.selected}
	if s.pid == 0 {
		return amber.Render("○ Proxy already stopped"), next.details()
	}
	lines := []string{
		fmt.Sprintf("Xray stopped for %s (PID %d).", fallback(s.active, "unknown profile"), s.pid),
		"Your saved profiles are unchanged.", "",
	}
	return green.Render("✓ Proxy stopped"), append(lines, next.details()...)
}

// Called under the same state lock as start and stop. Uninstall uses stop
// directly, without displaying the interactive proxy controls.
func changeProxy(action, name string) error {
	before := inspectProxy()
	if action == "stop" {
		if before.pid != 0 {
			fmt.Println(proxyText(amber.Render("  ◐ Stopping Xray…")))
		}
		if err := stop(); err != nil {
			return fmt.Errorf("could not stop Xray (PID %d): %w", before.pid, err)
		}
		title, lines := before.stoppedResult()
		showProxy(title, lines...)
		return nil
	}
	if before.pid != 0 {
		if !before.ready() {
			showProxy(amber.Render("◐ Proxy not ready"), before.details()...)
			return fmt.Errorf("stop Xray before trying again")
		}
		showProxy(green.Render("● Proxy already running"), before.details()...)
		if name != "" && name != before.active {
			return fmt.Errorf("profile unchanged. Run rahkit stop before starting another profile")
		}
		fmt.Println("  To switch profiles, stop the proxy first (option 3).")
		return nil
	}
	if name == "" {
		name = before.selected
	}
	if name == "" {
		return fmt.Errorf("no profile selected. Add one with option 1 or rahkit add main")
	}
	if _, err := profile(name); err != nil {
		return err
	}
	fmt.Println(proxyText(cyan.Render("  ◐ Starting Xray") + " with " + name + "…"))
	if err := start(name); err != nil {
		return fmt.Errorf("could not start profile %s: %w", name, err)
	}
	after := inspectProxy()
	if !after.ready() {
		return fmt.Errorf("Xray lost a local listener. Check rahkit status")
	}
	showProxy(green.Render("✓ Proxy started"), after.details()...)
	return nil
}
