package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func chooseConnection(tty bool, ask func(string) string) (direct, back bool, err error) {
	options := []option{
		{"1", "", "Through Xray", "Use the running Xray proxy for this download."},
		{"2", "", "Direct connection", "Connect without using the proxy."},
		{"0", "", "Back", "Return to the main menu."},
	}
	index := 0
	if !ready() {
		options[0].title += " (stopped)"
		options[0].hint = "Start Xray from the main menu first."
		index = 1
	}
	var key string
	if tty {
		n, e := choose("Choose connection", options, index)
		if e != nil || n < 0 {
			return false, true, e
		}
		key = options[n].key
	} else {
		for _, item := range options {
			fmt.Printf("  [%s] %s\n", item.key, item.title)
		}
		key = ask("Choose connection")
	}
	switch key {
	case "1":
		return false, false, requireProxy()
	case "2":
		return true, false, nil
	default:
		return false, true, nil
	}
}

func menu() error {
	reader := bufio.NewReader(os.Stdin)
	tty := interactive()
	paint := func(s string) string {
		if _, off := os.LookupEnv("NO_COLOR"); off || !tty {
			return ansi.Strip(s)
		}
		return s
	}
	ask := func(label string) string {
		fmt.Print(paint(cyan.Render("  › ") + label + dim.Render("  ❯ ")))
		s, e := reader.ReadString('\n')
		if e != nil {
			return ""
		}
		return strings.TrimSpace(s)
	}
	selected := 0
	for {
		var key string
		if tty {
			n, err := choose("VPS manager", actions, selected)
			if err != nil {
				return err
			}
			if n < 0 || actions[n].key == "0" {
				return nil
			}
			selected = n
			key = actions[n].key
			fmt.Print("\033[H\033[2J")
			fmt.Println(paint(cyan.Render("  ◆ RahKit  ") + pink.Render(actions[n].title) + "\n  " + dim.Render(actions[n].hint) + "\n"))
		} else {
			fmt.Println("RahKit", version)
			status()
			for _, item := range actions {
				if item.group != "" {
					fmt.Println("\n" + item.group)
				}
				fmt.Printf("  [%s] %s\n", item.key, item.title)
			}
			key = ask("Select")
		}
		var direct bool
		if key == "7" || key == "10" || key == "17" {
			var back bool
			var err error
			direct, back, err = chooseConnection(tty, ask)
			if err != nil {
				fmt.Println(paint(amber.Render("  ✕ ")), err)
				ask("Enter to return")
				continue
			}
			if back {
				continue
			}
		}
		var a []string
		switch key {
		case "", "0":
			return nil
		case "1":
			name := ask(`Choose a short name for this connection, for example main or backup.
    Use letters, numbers, - or _. You’ll paste the link next.
    Profile name (Enter to cancel)`)
			if name == "" {
				continue
			}
			a = []string{"add", name}
		case "2":
			if pid() != 0 {
				a = []string{"start"}
				break
			}
			if tty {
				items, index := profileOptions()
				if len(items) == 0 {
					fmt.Println("  No saved profiles. Choose 1 → Add a profile, then try again.")
					ask("Enter to return")
					continue
				}
				n, err := choose("Start proxy · Choose a profile", items, index)
				if err != nil {
					return err
				}
				if n < 0 {
					continue
				}
				a = []string{"start", items[n].title}
				break
			}
			a = []string{"start", fallback(ask("Name ["+read(state("selected"))+"]"), read(state("selected")))}
		case "3":
			a = []string{"stop"}
		case "4":
			command := ask(`Type a command to run through Xray, for example curl -I https://github.com
    Only run commands you trust. Leave this blank to cancel.
    Command`)
			if command == "" {
				continue
			}
			a = []string{"run", command}
		case "5":
			a = []string{"shell"}
		case "6":
			var mode string
			if tty {
				n, err := choose("Install Docker", installOptions, 0)
				if err != nil {
					return err
				}
				if n < 0 {
					continue
				}
				mode = []string{"proxy", "direct", "snapshot", "prepare", "offline"}[n]
			} else {
				mode = fallback(ask("proxy [default] / direct / snapshot / prepare / offline"), "proxy")
			}
			a = []string{"install", mode}
			if mode != "direct" && mode != "proxy" {
				instruction := map[string]string{
					"snapshot": "Name a new folder for this VPS’s package list, for example ~/target.",
					"prepare":  "Enter the copied folder containing status and target, for example ~/target.",
					"offline":  "Enter the folder containing the .deb files and SHA256SUMS, for example ~/packages.",
				}[mode]
				dir := ask(instruction + "\n    Folder (Enter to cancel)")
				if dir == "" {
					continue
				}
				a = append(a, menuPath(dir))
			}
		case "7":
			args, err := pullMenu(tty, direct, ask)
			if err != nil {
				fmt.Println(paint(amber.Render("  ✕ ")), err)
				ask("Enter to return")
				continue
			}
			if len(args) == 0 {
				continue
			}
			a = append([]string{"pull"}, args...)
		case "8", "10":
			action := "export"
			if key == "10" {
				action = "fetch"
			}
			args, err := archiveMenu(action, tty, direct, ask)
			if err != nil {
				fmt.Println(paint(amber.Render("  ✕ ")), err)
				ask("Enter to return")
				continue
			}
			if len(args) == 0 {
				continue
			}
			a = args
		case "9", "11":
			file := existingArchive(ask)
			if file == "" {
				continue
			}
			if key == "9" {
				a = []string{"import", file}
				break
			}
			host := ask(`Where should RahKit upload both files?
    Use the SSH login for the receiving VPS, for example user@203.0.113.10.
    An SSH alias also works. You need a trusted host and an SSH key.
    Files go to the remote login folder. Leave this blank to cancel.

    SSH login`)
			if host == "" {
				continue
			}
			a = []string{"send", file, host}
		case "12":
			if e := dns(nil); e != nil {
				return e
			}
			fmt.Println("  Reset removes all temporary DNS and routing overrides on that interface.")
			s := ask(`Press Enter to keep your current DNS settings.
    To change DNS, replace eth0 with your interface and use a tested IP.
    Example     set eth0 1.1.1.1
    Reset       reset eth0
    DNS command`)
			if s == "" {
				continue
			}
			a = append([]string{"dns"}, strings.Fields(s)...)
		case "13":
			if err := mirrorMenu(tty, ask); err != nil {
				return err
			}
			continue
		case "14":
			a = []string{"doctor"}
		case "15":
			a = []string{"help"}
		case "16", "17":
			var exitMenu bool
			var err error
			if key == "17" {
				exitMenu, err = runUpdate(false, !direct, reader)
			} else {
				exitMenu, err = uninstall(nil, reader)
			}
			if err != nil {
				fmt.Println(paint(amber.Render("  ✕ ")), err)
			}
			if exitMenu {
				return err
			}
			if err != nil || key == "17" {
				ask("Enter to return")
			}
			continue
		default:
			continue
		}
		if e := dispatch(a); e != nil {
			if key == "2" || key == "3" {
				showProxy(pink.Render("✕ Could not "+a[0]+" proxy"), e.Error())
			} else {
				fmt.Println(paint(amber.Render("  ✕ ")), e)
			}
		}
		ask("Enter to return")
	}
}
