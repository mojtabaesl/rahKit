package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Presets contain the exact registry references passed to crane.
var pullOptions = []option{
	{"1", "PasarGuard", "pasarguard/node:latest", "PasarGuard Node from Docker Hub."},
	{"2", "", "ghcr.io/pasarguard/node:latest", "PasarGuard Node from GitHub Container Registry."},
	{"3", "", "pasarguard/panel:latest", "PasarGuard Panel from Docker Hub."},
	{"4", "", "ghcr.io/pasarguard/panel:latest", "PasarGuard Panel from GitHub Container Registry."},
	{"5", "Web servers", "nginx:latest", "Nginx web server and reverse proxy."},
	{"6", "", "nginx:alpine", "Smaller Alpine-based Nginx image."},
	{"7", "", "caddy:2-alpine", "Caddy web server and reverse proxy."},
	{"8", "Data stores", "redis:7-alpine", "Redis cache and data store."},
	{"9", "", "postgres:16-alpine", "PostgreSQL database."},
	{"10", "", "mariadb:11", "MariaDB database."},
	{"11", "Utilities", "alpine:latest", "Minimal Linux environment."},
	{"12", "", "hello-world:latest", "Small image for testing a pull."},
	{"13", "Other", "Custom image or Compose file", "Type image names or use a Compose file. See examples next."},
	{"0", "", "Back", "Cancel without pulling any images."},
}

// Keep registry labels out of the image references passed to crane.
func pullLabel(ref string, compact bool) string {
	name, github := strings.CutPrefix(ref, "ghcr.io/")
	if !strings.HasPrefix(name, "pasarguard/") {
		return ref
	}
	if compact {
		name = strings.TrimSuffix(strings.TrimPrefix(name, "pasarguard/"), ":latest")
	}
	if github {
		return name + " (GitHub)"
	}
	return name + " (Docker)"
}

type pullPicker struct {
	picker
	direct  bool
	archive string
	marked  map[int]bool
}

func newPullPicker(direct bool) pullPicker {
	return pullPicker{picker: picker{items: pullOptions, width: 80, height: 24}, direct: direct, marked: make(map[int]bool)}
}

func (m pullPicker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		switch press.String() {
		case "d", "D":
			if m.archive != "" {
				return m, nil
			}
			m.direct = !m.direct
			m.digits = ""
			return m, nil
		case "c", "C":
			m.index = len(m.items) - 2
			m.chosen = true
			return m, tea.Quit
		case "space", " ":
			if m.index < len(m.items)-2 {
				if m.marked[m.index] {
					delete(m.marked, m.index)
				} else {
					m.marked[m.index] = true
				}
				m.digits = ""
				return m, nil
			}
		}
	}
	updated, cmd := m.picker.Update(msg)
	m.picker = updated.(picker)
	return m, cmd
}

func (m pullPicker) route() string {
	if m.direct {
		return "Direct"
	}
	return "Xray"
}

func (m pullPicker) View() tea.View {
	m.title = "Pull · " + m.route()
	if len(m.marked) > 0 {
		m.title += fmt.Sprintf(" · %d checked", len(m.marked))
	}
	m.controls = "↑↓ move   Space check   Enter pull   c custom   d route   Esc back"
	if m.width < 71 {
		m.controls = "Space check  ↵ pull  c custom  d route"
	}
	if m.width < 43 {
		m.controls = "Space ✓  ↵ pull  c add  d net"
	}
	if m.archive != "" {
		m.title = "Export · Choose local images"
		if m.archive == "fetch" {
			m.title = "Download · Choose images"
		}
		m.controls = "↑↓ move   Space check   Enter continue   c custom   Esc back"
		if m.width < 65 {
			m.controls = "Space check  ↵ next  c add  Esc back"
		}
	}
	m.items = append([]option(nil), m.items...)
	for i := 0; i < len(m.items)-2; i++ {
		mark := "[ ] "
		if m.marked[i] {
			mark = "[✓] "
		}
		label := m.items[i].title
		if m.archive != "export" {
			label = pullLabel(label, m.width < 47)
		}
		m.items[i].title = mark + label
	}
	if len(m.marked) > 0 && m.index < len(m.items)-2 {
		m.items[m.index].hint = "Enter pulls only checked images. Space toggles a check."
		if m.archive != "" {
			m.items[m.index].hint = fmt.Sprintf("%d checked. Press Enter to choose where to save them.", len(m.marked))
		}
	}
	return m.picker.View()
}

func (m pullPicker) customPrompt() string {
	prompt := "Custom pull · " + m.route() + `

    One image           nginx:latest
    Multiple images     nginx:latest redis:7-alpine
    Compose file        -f /srv/app/compose.yml

    Separate image names with spaces. Omit "docker pull".
    For Compose, type -f followed by the path to your file.
`
	if len(m.marked) > 0 {
		prompt += "    Your checked images will be pulled too.\n"
	}
	return prompt + `    Press Enter to pull. Leave the line blank and press Enter to cancel.

    What would you like to pull?`
}

func (m pullPicker) arguments(ask func(string) string) ([]string, error) {
	if !m.chosen || m.items[m.index].key == "0" {
		return nil, nil
	}
	var refs []string
	for i, item := range m.items {
		if m.marked[i] {
			refs = append(refs, item.title)
		}
	}
	if m.index == len(m.items)-2 {
		prompt := m.customPrompt()
		if m.archive != "" {
			prompt = `Which images should go in the file?
    Type names separated by spaces, for example nginx:latest redis:7-alpine
    Or type -f followed by your Compose file, for example -f /srv/app/compose.yml
    Checked images are included. Leave this blank to cancel.

    Images`
		}
		raw := strings.TrimSpace(ask(prompt))
		if raw == "" {
			return nil, nil
		}
		fields := strings.Fields(raw)
		if m.archive == "" && fields[0] == "--direct" {
			m.direct = true
			fields = fields[1:]
			raw = strings.TrimSpace(strings.TrimPrefix(raw, "--direct"))
		}
		if len(fields) > 1 && fields[0] == "-f" {
			fields = []string{"-f", menuPath(strings.TrimSpace(strings.TrimPrefix(raw, "-f")))}
		}
		custom, err := imageList(fields)
		if err != nil {
			return nil, err
		}
		refs = append(refs, custom...)
	} else if len(refs) == 0 {
		refs = append(refs, m.items[m.index].title)
	}
	var args []string
	if m.direct {
		args = append(args, "--direct")
	}
	seen := map[string]bool{}
	for _, ref := range refs {
		if !seen[ref] {
			args = append(args, ref)
			seen[ref] = true
		}
	}
	return args, nil
}

func pullMenu(tty, direct bool, ask func(string) string) ([]string, error) {
	return newPullPicker(direct).selectImages(tty, ask)
}

func (m pullPicker) selectImages(tty bool, ask func(string) string) ([]string, error) {
	if tty {
		m.refresh()
		result, err := tea.NewProgram(m).Run()
		if err != nil {
			return nil, err
		}
		m = result.(pullPicker)
	} else {
		for _, item := range m.items {
			label := item.title
			if m.archive != "export" {
				label = pullLabel(label, false)
			}
			fmt.Printf("  [%s] %s\n", item.key, label)
		}
		answer := ask("Choose a number or type image names (example: nginx:latest redis:7)\n    Enter " + m.items[len(m.items)-2].key + " for Compose help")
		if m.archive == "" && strings.HasPrefix(answer, "--direct ") {
			m.direct = true
			answer = strings.TrimSpace(strings.TrimPrefix(answer, "--direct "))
		}
		m.chosen = true
		for i, item := range m.items {
			if answer == item.key {
				m.index = i
				return m.arguments(ask)
			}
		}
		m.index = len(m.items) - 2
		return m.arguments(func(string) string { return answer })
	}
	return m.arguments(ask)
}
