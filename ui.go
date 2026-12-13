package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

const version = "v0.4.2"

type option struct{ key, group, title, hint string }

var actions = []option{
	{"1", "Proxy", "Add a profile", "Paste a VLESS, Shadowsocks, Trojan or VMess link (visible on screen)."},
	{"2", "", "Start proxy", "Choose a saved profile to start HTTP and SOCKS5."},
	{"3", "", "Stop proxy", "Disconnect this account’s running Xray process."},
	{"4", "", "Run a command", "Run a trusted Bash command through the proxy."},
	{"5", "", "Open proxied shell", "Start an interactive shell. Type exit to return."},
	{"6", "Docker & transfers", "Install Docker", "Choose a network route or prepare an offline installation."},
	{"7", "", "Pull images", "Choose popular images, enter a name or load a Compose file."},
	{"8", "", "Export images", "Choose images already in Docker and save them in one .tar.gz file."},
	{"9", "", "Import images", "Load a .tar or .tar.gz file into Docker. Local tags may be replaced."},
	{"10", "", "Fetch to file", "Download images to a .tar file for another VPS. No Docker required."},
	{"11", "", "Send via SFTP", "Upload an image file and its checksum to another VPS over SSH."},
	{"12", "Network & tools", "DNS finder", "Compare resolvers and optionally change link DNS."},
	{"13", "", "APT mirrors", "Benchmark, switch or restore system APT repositories."},
	{"14", "", "Connection diagnostics", "Compare direct and proxied HTTPS connectivity."},
	{"15", "", "CLI reference", "Show commands for scripting and automation."},
	{"16", "", "Uninstall RahKit", "Remove the program and choose whether to keep your data."},
	{"17", "", "Update RahKit", "Check GitHub for a newer release and confirm before installing."},
	{"0", "", "Exit", "Leave the menu. A running proxy will stay online."},
}
var installOptions = []option{
	{"1", "Online", "Through Xray", "Use the running proxy to download Docker packages."},
	{"2", "", "Direct connection", "Use this VPS’s own connection to APT repositories."},
	{"3", "Offline", "1. Snapshot this VPS", "Record installed package versions on the target."},
	{"4", "", "2. Prepare packages", "Download packages on a matching connected VPS."},
	{"5", "", "3. Install packages", "Verify and install the transferred packages on the target."},
}

func style(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }

var (
	cyan   = style("#54DBFF").Bold(true)
	blue   = style("#618EFF").Bold(true)
	purple = style("#B997FF").Bold(true)
	pink   = style("#FF94CD").Bold(true)
	green  = style("#61DEA4")
	amber  = style("#FFBD73")
	dim    = style("#8799B6")
	rule   = style("#436088")
	focus  = style("#F4FBFF").Bold(true).Background(lipgloss.Color("#224365"))
)

func interactive() bool {
	return os.Getenv("TERM") != "dumb" && term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

type picker struct {
	title                   string
	items                   []option
	index, width, height    int
	digits                  string
	lastDigit               time.Time
	chosen                  bool
	system, summary, detail string
	controls                string
}

func (m *picker) refresh() {
	host, _ := os.Hostname()
	id, code, _ := distro()
	m.system = strings.Join(strings.Fields(host+"  "+fallback(id, runtime.GOOS)+" "+code+"  "+runtime.GOARCH), " ")
	proxy := amber.Render("○ Xray stopped")
	name := read(state("selected"))
	if ready() {
		proxy = green.Render("● Xray listening")
		name = read(state("active"))
	} else if pid() > 0 {
		proxy = amber.Render("◐ Xray starting")
	}
	docker := dim.Render("○ Docker CLI absent")
	if _, e := exec.LookPath("docker"); e == nil {
		docker = green.Render("● Docker CLI installed")
	}
	m.summary = proxy + "   " + docker
	m.detail = dim.Render("Profile  ") + fallback(name, "none") + dim.Render("    HTTP  ") + httpAddr + dim.Render("    SOCKS5  ") + socksAddr
}

type refreshMsg struct{}

func refreshLater() tea.Cmd {
	return tea.Tick(5*time.Second, func(time.Time) tea.Msg { return refreshMsg{} })
}
func (m picker) Init() tea.Cmd { return refreshLater() }
func (m picker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case refreshMsg:
		m.refresh()
		return m, refreshLater()
	case tea.KeyPressMsg:
		key := msg.String()
		n := len(m.items)
		if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
			if time.Since(m.lastDigit) > 1500*time.Millisecond {
				m.digits = ""
			}
			m.lastDigit = time.Now()
			for _, candidate := range []string{m.digits + key, key} {
				for i, item := range m.items {
					if item.key == candidate {
						m.index = i
						m.digits = candidate
						return m, nil
					}
				}
			}
			m.digits = ""
			return m, nil
		}
		m.digits = ""
		switch key {
		case "ctrl+c", "ctrl+d", "q", "Q", "esc":
			return m, tea.Quit
		case "up", "k", "shift+tab":
			m.index = (m.index + n - 1) % n
		case "down", "j", "tab":
			m.index = (m.index + 1) % n
		case "pgup":
			m.index = max(0, m.index-5)
		case "pgdown":
			m.index = min(n-1, m.index+5)
		case "home", "g":
			m.index = 0
		case "end", "G":
			m.index = n - 1
		case "enter", "space", " ":
			m.chosen = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func fit(s string, width int) string {
	return ansi.Truncate(s, max(0, width), "…")
}
func ends(left, right string, w int) string {
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return fit(left, w)
	}
	return left + strings.Repeat(" ", gap) + right
}
func (m picker) View() tea.View {
	width := max(1, min(78, m.width-4))
	height := max(1, m.height)
	var lines []string
	if height >= 7 {
		brand := cyan.Render("◆ RahKit") + "  " + pink.Render(m.title)
		title := ends(brand, dim.Render(version), width)
		if height >= 33 && width >= 48 && m.title == "VPS manager" {
			logo := []string{
				" █████▄        ██     ██  ██  ██  ██",
				" ██  ██ ▄███▄  ████▄  ██ ██       ████",
				" █████▀ ▄▄▄▄██ ██ ██  ████    ██  ██",
				" ██ ██  ██  ██ ██ ██  ██ ██   ██  ██",
				" ██  ██ ▀███▀█ ██ ██  ██  ██  ██  ▀███",
			}
			for i, s := range logo {
				lines = append(lines, []lipgloss.Style{cyan, cyan, blue, blue, purple}[i].Render(s))
			}
			lines = append(lines, ends(brand+"  "+dim.Render(version), dim.Render(m.system), width), "")
		} else if height >= 28 && width >= 36 {
			box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#436088")).Padding(0, 1)
			lines = append(lines, strings.Split(box.Render(ends(brand, dim.Render(version), width-4)), "\n")...)
			lines = append(lines, dim.Render(m.system))
		} else {
			lines = append(lines, title)
		}
		lines = append(lines, m.summary)
		if height >= 25 {
			lines = append(lines, m.detail)
		}
		if height >= 30 {
			lines = append(lines, "")
		}
	}
	var rows []string
	selected := 0
	for i, item := range m.items {
		if item.group != "" {
			label := purple.Render(item.group)
			rows = append(rows, label+" "+rule.Render(strings.Repeat("─", max(0, width-lipgloss.Width(label)-1))))
		}
		number := fmt.Sprintf("%2s", item.key)
		if i == m.index {
			selected = len(rows)
			text := " " + number + "  " + item.title
			rows = append(rows, cyan.Render("❯ ")+focus.Render(text+strings.Repeat(" ", max(0, width-2-lipgloss.Width(text)))))
		} else {
			rows = append(rows, "   "+cyan.Render(number)+"  "+item.title)
		}
	}
	footer := []string{cyan.Render("↑↓") + " move   " + cyan.Render("↵") + " select   " + cyan.Render("0–9") + " jump   " + cyan.Render("esc") + " back   " + cyan.Render("q") + " quit"}
	if width < 52 {
		footer[0] = "↑↓ move  ↵ select  q quit"
	}
	if m.controls != "" {
		footer[0] = cyan.Render(m.controls)
	}
	if height >= 5 {
		footer = append([]string{pink.Render("› ") + m.items[m.index].hint}, footer...)
	}
	if height >= 16 {
		footer = append([]string{rule.Render(strings.Repeat("─", width))}, footer...)
	}
	capacity := min(len(rows), max(1, height-len(lines)-len(footer)))
	top := min(max(0, selected-capacity/2), len(rows)-capacity)
	lines = append(lines, rows[top:top+capacity]...)
	if capacity < len(rows) {
		footer[len(footer)-1] = ends(footer[len(footer)-1], dim.Render(fmt.Sprintf("%d/%d", m.index+1, len(m.items))), width)
	}
	lines = append(lines, footer...)
	for i, s := range lines {
		lines[i] = fit("  "+fit(s, width), m.width)
		if _, ok := os.LookupEnv("NO_COLOR"); ok {
			lines[i] = ansi.Strip(lines[i])
		}
	}
	view := tea.NewView(strings.Join(lines[:min(height, len(lines))], "\n"))
	view.AltScreen = true
	return view
}

func choose(title string, items []option, index int) (int, error) {
	m := picker{title: title, items: items, index: index, width: 80, height: 24}
	m.refresh()
	result, err := tea.NewProgram(m).Run()
	if err != nil {
		return -1, err
	}
	choice := result.(picker)
	if !choice.chosen {
		return -1, nil
	}
	return choice.index, nil
}
func profileOptions() ([]option, int) {
	var items []option
	current := read(state("selected"))
	index := 0
	for i, name := range profiles() {
		if name == current {
			index = i
		}
		items = append(items, option{key: strconv.Itoa(i + 1), title: name, hint: "Start Xray using the " + name + " profile."})
	}
	return items, index
}
