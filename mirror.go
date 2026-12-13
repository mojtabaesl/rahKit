package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
)

var mirrorOptions = []option{
	{"1", "System APT", "Find and apply fastest mirror", "Review the fastest working mirror before changing system APT."},
	{"2", "", "Benchmark Iranian mirrors", "Test only Iranian mirrors. No changes."},
	{"3", "", "Benchmark international mirrors", "Test international mirrors. No changes."},
	{"4", "", "Benchmark all mirrors", "Rank by measured index download speed. No changes."},
	{"5", "", "Choose a mirror manually", "Select a result by number or paste an HTTPS mirror root."},
	{"6", "Configuration", "Show current APT sources", "Show recognized distribution sources and any kit override."},
	{"7", "", "Restore previous sources", "Undo the last system change from a local backup."},
	{"8", "", "Use official repositories", "Switch recognized sources to the distribution defaults."},
	{"9", "RahKit only", "Set private override", "Use a mirror only for this account’s RahKit Docker installer."},
	{"10", "", "Clear private override", "Return RahKit to system APT sources."},
	{"0", "", "Back", "Return to the main menu."},
}

func mirrorMenu(tty bool, ask func(string) string) error {
	selected := 0
	for {
		var key string
		if tty {
			n, err := choose("APT mirror manager", mirrorOptions, selected)
			if err != nil || n < 0 {
				return err
			}
			selected = n
			key = mirrorOptions[n].key
			fmt.Print("\033[H\033[2J")
		} else {
			for _, o := range mirrorOptions {
				fmt.Printf("  [%s] %s\n", o.key, o.title)
			}
			key = ask("Select")
		}
		args := map[string][]string{
			"1": {"auto"}, "2": {"test", "--iran"}, "3": {"test", "--international"}, "4": {"test"},
			"5": {"pick"}, "6": {"current"}, "7": {"restore"}, "8": {"official"}, "10": {"reset"},
		}[key]
		if key == "9" {
			url := ask("Enter the base URL of your APT mirror, for example https://deb.debian.org/debian for Debian.\n    HTTPS URL (Enter to cancel)")
			if url == "" {
				continue
			}
			args = []string{"set", url}
		}
		if args == nil {
			return nil
		}
		if err := runMirror(args, ask); err != nil {
			fmt.Println("RahKit:", err)
		}
		ask("Enter to return to APT mirrors")
	}
}

func mirror(args []string) error {
	in := bufio.NewReader(os.Stdin)
	return runMirror(args, func(label string) string {
		fmt.Print(label, " > ")
		s, e := in.ReadString('\n')
		if e != nil {
			return ""
		}
		return strings.TrimSpace(s)
	})
}

func runMirror(args []string, ask func(string) string) error {
	path := state("mirror.list")
	if len(args) == 1 && args[0] == "reset" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		fmt.Println("RahKit now uses system APT sources.")
		return nil
	}
	id, code, err := distro()
	if err != nil {
		return err
	}
	repo := repository{id, code, runtime.GOARCH}
	system := aptSystem{repo, "/etc/apt", updateAPT}
	c := newMirrorClient(repo)
	action := "test"
	if len(args) > 0 {
		action = args[0]
		args = args[1:]
	}
	if len(args) > 1 {
		return errors.New("too many arguments. Run rahkit help")
	}
	arg := ""
	if len(args) == 1 {
		arg = args[0]
	}
	fmt.Printf("APT · %s %s · %s\n", id, code, repo.arch)
	var base, sec string
	switch action {
	case "test", "auto", "pick":
		if arg != "" && arg != "--iran" && arg != "--international" {
			return errors.New("use --iran or --international")
		}
		scores := c.rank(arg)
		if action == "pick" {
			answer := ask("Result number or HTTPS URL (Enter to cancel)")
			if answer == "" {
				return nil
			}
			if n, err := strconv.Atoi(answer); err == nil {
				if n < 1 || n > len(scores) {
					return errors.New("invalid result number")
				}
				base = scores[n-1].base
			} else {
				base, err = cleanBase(answer)
				if err != nil {
					return err
				}
				if err = c.probe(base).err; err != nil {
					return err
				}
			}
		} else {
			if len(scores) == 0 {
				return errors.New("no usable mirrors found")
			}
			if action == "test" {
				return nil
			}
			base = scores[0].base
			sec, err = c.security(base)
			if err != nil && c.id == "ubuntu" {
				// The preferred archive may lack -security while the official host is blocked.
				for _, other := range scores[1:] {
					if _, e := c.release(other.base, "-security"); e == nil {
						sec, err = other.base, nil
						break
					}
				}
			}
			if err != nil {
				return err
			}
		}
	case "set", "apply":
		base, err = cleanBase(arg)
		if err != nil {
			return err
		}
		if err = c.probe(base).err; err != nil {
			return err
		}
	case "current", "restore", "official":
		if len(args) != 0 {
			return errors.New("unexpected argument")
		}
		if action == "current" {
			previous := ""
			if os.Geteuid() == 0 {
				b, path, e := system.latest()
				if e != nil {
					return e
				}
				previous = b.Mirror
				if path != "" {
					fmt.Println("Latest backup:", path)
				}
			}
			_, rows, e := system.inspect("", "", previous)
			if e != nil {
				return e
			}
			fmt.Println("Recognized distribution sources:")
			for _, row := range rows {
				fmt.Println(" ", row)
			}
			if len(rows) == 0 {
				fmt.Println("  None recognized")
			}
			if override := read(path); override != "" {
				fmt.Println("RahKit override:\n" + override)
			} else {
				fmt.Println("No RahKit-only override.")
			}
			return nil
		}
		if action == "restore" {
			return system.change("", "", true, ask)
		}
		base, sec = repo.official()
		if err = c.probe(base).err; err != nil {
			return err
		}
		if _, err = c.release(sec, "-security"); err != nil {
			return err
		}
	default:
		return errors.New("unknown mirror command. Run rahkit help")
	}
	if sec == "" {
		sec, err = c.security(base)
		if err != nil {
			return err
		}
	}
	if action == "set" {
		if err = save(path, []byte(sourceList(id, code, base, sec))); err != nil {
			return err
		}
		fmt.Println("Saved RahKit-only APT override:", path)
		return nil
	}
	return system.change(base, sec, false, ask)
}

func sourceList(id, code, base, security string) string {
	components := "main"
	if id == "ubuntu" {
		components = "main restricted universe multiverse"
	}
	return fmt.Sprintf("deb %s %s %s\ndeb %s %s-updates %s\ndeb %s %s-security %s\n", base, code, components, base, code, components, security, code, components)
}
