package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
)

const usage = `RahKit   |   Linux VPS toolkit

  add NAME [FILE]                   paste a visible link, use stdin or trusted JSON
  profiles | start [NAME] | stop | status | doctor
  run COMMAND [ARG ...]             proxy-aware apps only
  run 'shell pipeline' | shell      Bash with proxy environment
  install [proxy|direct]            distro Docker packages
  install snapshot NEW_DIR          record target package state
  install prepare SNAPSHOT_DIR      connected machine, same OS/arch
  install offline PACKAGE_DIR       install checked local packages
  pull [--direct] [IMAGES]          open picker or pull into local Docker
  fetch [--direct] FILE.tar IMAGES  registry → portable archive
  export FILE.tar.gz IMAGES         local Docker → compressed archive
  send FILE USER@HOST               resume via SFTP, SSH keys required
  import FILE                       verify .sha256 and docker load
  dns [test [IP ...] | set INTERFACE IP ... | reset INTERFACE]
  mirror test [--iran|--international]  benchmark directly without changes
  mirror auto [--iran|--international]  recommend and confirm system change
  mirror pick | apply HTTPS_URL | official   switch system APT sources
  mirror current | restore             inspect sources or undo last change
  mirror set HTTPS_URL | reset         RahKit-only override
  update [--check] [--direct]       check or install the latest GitHub release
  uninstall [--keep | --purge]      remove RahKit after confirmation

IMAGES can also be -f compose.yml with Docker Compose v2.
Use --platform=linux/amd64 or --platform=linux/arm64 before FILE for fetch.
Run rahkit without arguments for the interactive menu.`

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
	if _, err := os.Stat(local(".global")); err == nil {
		account, err := user.Current()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		stateRoot = filepath.Join(account.HomeDir, "rahKit", "state")
	}
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Println("RahKit", version)
		return
	}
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
		fmt.Fprintln(os.Stderr, "RahKit:", e)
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
func readProfileInput(file string) (string, error) {
	if file != "" {
		b, e := os.ReadFile(file)
		return string(b), e
	}
	if st, e := os.Stdin.Stat(); e == nil && st.Mode()&os.ModeCharDevice != 0 {
		fmt.Fprint(os.Stderr, "Share link (visible on screen) > ")
		return bufio.NewReader(os.Stdin).ReadString('\n')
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
	case "update":
		_, err := update(args, bufio.NewReader(os.Stdin))
		return err
	case "uninstall":
		_, err := uninstall(args, bufio.NewReader(os.Stdin))
		return err
	case "status":
		status()
		return nil
	case "profiles":
		fmt.Println("Selected:", read(state("selected")), "\nAvailable:", strings.Join(profiles(), ", "))
		return nil
	case "add", "start", "stop":
		lock, e := lockState()
		if e != nil {
			return e
		}
		defer lock.Close()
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
		raw, e := readProfileInput(file)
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
	case "pull":
		if interactive() && (len(args) == 0 || len(args) == 1 && args[0] == "--direct") {
			reader := bufio.NewReader(os.Stdin)
			picked, err := pullMenu(true, len(args) == 1, func(label string) string {
				fmt.Print(label, " > ")
				line, e := reader.ReadString('\n')
				if e != nil {
					return ""
				}
				return strings.TrimSpace(line)
			})
			if err != nil || len(picked) == 0 {
				return err
			}
			args = picked
		}
		return images(action, args)
	case "export", "import", "fetch", "send":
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
		return runCommand(first() == "proxy", append([]string{"bash", local("docker.sh"), state("")}, args...)...)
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
