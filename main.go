package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

const usage = `rahKit   |   Linux VPS toolkit

  add NAME [FILE]                   read hidden link, stdin or trusted JSON
  profiles | start [NAME] | stop | status | doctor
  run COMMAND [ARG ...]             proxy-aware apps only
  run 'shell pipeline' | shell      Bash with proxy environment
  install [proxy|direct]            distro Docker packages
  install snapshot NEW_DIR          record target package state
  install prepare SNAPSHOT_DIR      connected machine, same OS/arch
  install offline PACKAGE_DIR       install checked local packages
  pull [--direct] IMAGES            registry → local Docker
  fetch [--direct] FILE.tar IMAGES  registry → portable archive
  export FILE.tar.gz IMAGES         local Docker → compressed archive
  send FILE USER@HOST               resume via SFTP, SSH keys required
  import FILE                       verify .sha256 and docker load
  dns [test [IP ...] | set INTERFACE IP ... | reset INTERFACE]
  mirror [set HTTPS_URL | reset]    kit-scoped APT selection

IMAGES can also be -f compose.yml with Docker Compose v2.
Use --platform=linux/amd64 or --platform=linux/arm64 before FILE for fetch.
Run without arguments for the interactive menu.`

func main() {
	exe, e := os.Executable()
	if e != nil {
		panic(e)
	}
	exe, e = filepath.EvalSymlinks(exe)
	if e != nil {
		panic(e)
	}
	home = filepath.Dir(exe)
	if len(os.Args) > 1 && (os.Args[1] == "help" || os.Args[1] == "--help") {
		fmt.Println(usage)
		return
	}
	if e = os.MkdirAll(state("profiles"), 0700); e == nil {
		if len(os.Args) == 1 {
			e = menu()
		} else {
			e = dispatch(os.Args[1:])
		}
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, "rahKit:", e)
		var exit *exec.ExitError
		if errors.As(e, &exit) && exit.ExitCode() > 0 {
			os.Exit(exit.ExitCode())
		}
		os.Exit(1)
	}
}
func status() {
	id, code, _ := distro()
	proxy := "stopped"
	if ready() {
		proxy = "listening  /  " + read(state("active"))
	} else if pid() != 0 {
		proxy = "starting or degraded"
	}
	docker := "absent"
	if _, e := exec.LookPath("docker"); e == nil {
		docker = "installed"
	}
	fmt.Printf("  %-9s %-10s %-8s    Docker  %s\n", fallback(id, runtime.GOOS), code, runtime.GOARCH, docker)
	fmt.Printf("  Xray     %s\n  HTTP     %s    SOCKS5  %s\n", proxy, httpAddr, socksAddr)
}
func readSecret(file string) (string, error) {
	if file != "" {
		b, e := os.ReadFile(file)
		return string(b), e
	}
	if st, e := os.Stdin.Stat(); e == nil && st.Mode()&os.ModeCharDevice != 0 {
		c := exec.Command("bash", "-c", `IFS= read -rs -p 'Share link (hidden) > ' link || exit 1; printf '%s' "$link"`)
		c.Stdin = os.Stdin
		c.Stderr = os.Stderr
		b, e := c.Output()
		fmt.Println()
		return string(b), e
	}
	b, e := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	return string(b), e
}
func dispatch(a []string) error {
	if len(a) == 0 {
		return nil
	}
	action, args := a[0], a[1:]
	first := func() string {
		if len(args) > 0 {
			return args[0]
		}
		return ""
	}
	switch action {
	case "status":
		status()
		return nil
	case "profiles":
		fmt.Println("Selected:", read(state("selected")), "\nAvailable:", strings.Join(profiles(), ", "))
		return nil
	case "add", "start", "stop":
		lock, e := os.OpenFile(state("lock"), os.O_CREATE|os.O_RDWR, 0600)
		if e != nil {
			return e
		}
		defer lock.Close()
		if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); e != nil {
			return e
		}
		if action == "stop" {
			return stop()
		}
		if action == "start" {
			if runtime.GOOS != "linux" {
				return errors.New("Xray process management requires Linux")
			}
			return start(first())
		}
		if len(args) < 1 || len(args) > 2 {
			return errors.New("add NAME [FILE]")
		}
		if _, e = profile(first()); e != nil {
			return e
		}
		file := ""
		if len(args) == 2 {
			file = args[1]
		}
		raw, e := readSecret(file)
		if e != nil {
			return e
		}
		if e = addProfile(first(), raw); e == nil {
			fmt.Println("Saved and selected", first())
		}
		return e
	case "run":
		if len(args) == 1 {
			return runCommand(true, "bash", "-o", "pipefail", "-c", args[0])
		}
		return runCommand(true, args...)
	case "shell":
		return runCommand(true, "bash", "-i")
	case "pull", "export", "import", "fetch", "send":
		return images(action, args)
	case "install":
		if len(args) == 0 {
			args = []string{"proxy"}
		}
		switch first() {
		case "direct", "proxy":
			if len(args) != 1 {
				return errors.New("install direct or install proxy")
			}
		case "snapshot", "prepare", "offline":
			if len(args) != 2 || args[1] == "" {
				return errors.New("specify a directory")
			}
		default:
			return errors.New("unknown install mode")
		}
		return runCommand(first() == "proxy", append([]string{"bash", local("docker.sh")}, args...)...)
	case "doctor":
		doctor()
		return nil
	case "dns":
		return dns(args)
	case "mirror":
		return mirror(args)
	case "help":
		fmt.Println(usage)
		return nil
	}
	return errors.New("unknown command. Run rahkit help")
}

func menu() error {
	reader := bufio.NewReader(os.Stdin)
	ask := func(label string) string {
		fmt.Printf("  %s > ", label)
		s, e := reader.ReadString('\n')
		if e != nil {
			return ""
		}
		return strings.TrimSpace(s)
	}
	color, reset, dim := "\033[1;36m", "\033[0m", "\033[2m"
	if _, ok := os.LookupEnv("NO_COLOR"); ok || os.Getenv("TERM") == "dumb" {
		color, reset, dim = "", "", ""
	}
	for {
		fmt.Println(color + "\n  ┌──────────────────────────────────────────────────┐\n  │  rahKit                 VPS toolkit     v0.1.0   │\n  └──────────────────────────────────────────────────┘" + reset)
		status()
		fmt.Println(color + "\n  PROXY" + reset + dim + "    " + strings.Join(profiles(), "  ") + reset)
		fmt.Println("  [1] Add profile       [2] Start       [3] Stop\n  [4] Run one-liner     [5] Proxied shell")
		fmt.Println(color + "\n  DOCKER & TRANSFER" + reset)
		fmt.Println("  [6] Install Docker    [7] Pull images\n  [8] Export from Docker      [9] Import archive\n  [10] Fetch to file          [11] Send via SFTP")
		fmt.Println(color + "\n  NETWORK" + reset)
		fmt.Print("  [12] DNS finder       [13] APT mirrors\n  [14] Diagnostics      [15] CLI help    [0] Exit\n")
		var a []string
		switch ask("Select") {
		case "", "0":
			return nil
		case "1":
			a = []string{"add", ask("Profile name")}
		case "2":
			a = []string{"start", fallback(ask("Name ["+read(state("selected"))+"]"), read(state("selected")))}
		case "3":
			a = []string{"stop"}
		case "4":
			a = []string{"run", ask("Trusted Bash command")}
		case "5":
			a = []string{"shell"}
		case "6":
			fmt.Println("  Offline steps: snapshot here → prepare abroad → offline here")
			mode := fallback(ask("proxy [default] / direct / snapshot / prepare / offline"), "proxy")
			a = []string{"install", mode}
			if mode != "direct" && mode != "proxy" {
				a = append(a, ask("Directory"))
			}
		case "7":
			a = append([]string{"pull"}, strings.Fields(ask("[--direct] image:tag ... or -f compose.yml"))...)
		case "8":
			a = append([]string{"export", ask("New .tar.gz path")}, strings.Fields(ask("Images or -f compose.yml"))...)
		case "9":
			a = []string{"import", ask("Archive path")}
		case "10":
			a = []string{"fetch"}
			if ask("Use direct connection? [y/N]") == "y" {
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
			if e := mirror(nil); e != nil {
				fmt.Println(e)
				continue
			}
			s := ask("Paste URL for rahKit only / reset / Enter to skip")
			if s == "" {
				continue
			}
			a = []string{"mirror", "set", s}
			if s == "reset" {
				a = []string{"mirror", "reset"}
			}
		case "14":
			a = []string{"doctor"}
		case "15":
			a = []string{"help"}
		default:
			continue
		}
		if e := dispatch(a); e != nil {
			fmt.Println("  Error:", e)
		}
		ask("Enter to return")
	}
}
