package main

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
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
			a = []string{"add", ask("Profile name")}
		case "2":
			if tty {
				items, index := profileOptions()
				if len(items) == 0 {
					fmt.Println("  Add a profile with option 1 first.")
					ask("Enter to return")
					continue
				}
				n, err := choose("Start proxy", items, index)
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
			a = []string{"run", ask("Trusted Bash command")}
		case "5":
			a = []string{"shell"}
		case "6":
			fmt.Println("  Offline steps: snapshot here → prepare abroad → offline here")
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
				a = append(a, ask("Directory"))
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
		case "8":
			a = append([]string{"export", ask("New .tar.gz path")}, strings.Fields(ask("Images or -f compose.yml"))...)
		case "9":
			a = []string{"import", ask("Archive path")}
		case "10":
			a = []string{"fetch"}
			if direct {
				a = append(a, "--direct")
			}
			a = append(a, "--platform="+fallback(ask("Platform [linux/"+runtime.GOARCH+"]"), "linux/"+runtime.GOARCH), ask("New .tar path"))
			a = append(a, strings.Fields(ask("Images or -f compose.yml"))...)
		case "11":
			a = []string{"send", ask("Archive path"), ask("SSH alias or user@host")}
		case "12":
			if e := dns(nil); e != nil {
				return e
			}
			fmt.Println("  Changes live systemd-resolved link settings. Reset reverts all link overrides.")
			s := ask("set INTERFACE IP ... / reset INTERFACE / Enter to skip")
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
			fmt.Println(paint(amber.Render("  ✕ ")), e)
		}
		ask("Enter to return")
	}
}
