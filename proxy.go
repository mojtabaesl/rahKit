package main

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const httpAddr = "127.0.0.1:10809"
const socksAddr = "127.0.0.1:10808"
const httpProxy = "http://" + httpAddr

var home, stateRoot string

func local(path ...string) string { return filepath.Join(home, filepath.Join(path...)) }
func state(s string) string {
	if stateRoot != "" {
		return filepath.Join(stateRoot, s)
	}
	return local("state", s)
}
func read(path string) string { b, _ := os.ReadFile(path); return strings.TrimSpace(string(b)) }
func save(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".rahkit-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ec := f.Close()
	if e != nil {
		return e
	}
	if ec != nil {
		return ec
	}
	return os.Rename(f.Name(), path)
}
func profile(name string) (string, error) {
	if !regexp.MustCompile(`^[a-zA-Z0-9_-]{1,48}$`).MatchString(name) {
		return "", errors.New("use a profile name with letters, numbers, - or _")
	}
	return state("profiles/" + name + ".json"), nil
}
func profiles() []string {
	files, _ := filepath.Glob(state("profiles/*.json"))
	var names []string
	for _, f := range files {
		names = append(names, strings.TrimSuffix(filepath.Base(f), ".json"))
	}
	return names
}
func addProfile(name, raw string) error {
	p, e := profile(name)
	if e != nil {
		return e
	}
	if _, e = os.Stat(p); !os.IsNotExist(e) {
		return errors.New("profile exists, choose another name")
	}
	b, e := configuration(raw)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(state(""), "check-*.json")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	f.Close()
	if e != nil {
		return e
	}
	cmd := exec.Command(local("bin/xray"), "run", "-test", "-config", f.Name())
	if e = cmd.Run(); e != nil {
		return fmt.Errorf("Xray config check failed (details hidden to protect credentials): %w", e)
	}
	if e = save(p, b); e != nil {
		return e
	}
	return save(state("selected"), []byte(name))
}
func lockState() (*os.File, error) {
	lock, err := os.OpenFile(state("lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		lock.Close()
		return nil, err
	}
	return lock, nil
}

func pid() int {
	p, _ := strconv.Atoi(read(state("pid")))
	if p <= 1 {
		return 0
	}
	bin, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", p))
	if err != nil || !ownedXray(bin) {
		return 0
	}
	args, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", p))
	if !bytes.Contains(args, []byte("\x00"+state("active.json")+"\x00")) {
		return 0
	}
	return p
}
func listening(addr string) bool {
	c, e := net.DialTimeout("tcp", addr, 250*time.Millisecond)
	if e != nil {
		return false
	}
	c.Close()
	return true
}
func ready() bool { return pid() != 0 && listening(httpAddr) && listening(socksAddr) }
func requireProxy() error {
	if !ready() {
		return errors.New("RahKit proxy is unavailable. Start a profile first")
	}
	return nil
}
func start(name string) error {
	if pid() != 0 {
		return errors.New("already running. Stop before changing profiles")
	}
	file, e := profile(name)
	if e != nil {
		return e
	}
	b, e := os.ReadFile(file)
	if os.IsNotExist(e) {
		return errors.New("profile not found. Run rahkit profiles to list saved names")
	}
	if e != nil {
		return e
	}
	for _, addr := range []string{httpAddr, socksAddr} {
		if listening(addr) {
			return fmt.Errorf("%s is already in use. Check which service owns this port", addr)
		}
	}
	if e = save(state("active.json"), b); e != nil {
		return e
	}
	log, e := os.OpenFile(state("xray.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if e != nil {
		return e
	}
	defer log.Close()
	cmd := exec.Command(local("bin/xray"), "run", "-config", state("active.json"))
	cmd.Dir = local("bin")
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if e = cmd.Start(); e != nil {
		return e
	}
	go cmd.Wait()
	for _, v := range []struct{ k, v string }{{"pid", strconv.Itoa(cmd.Process.Pid)}, {"selected", name}, {"active", name}} {
		if e = save(state(v.k), []byte(v.v)); e != nil {
			cmd.Process.Kill()
			return e
		}
	}
	for i := 0; i < 60; i++ {
		time.Sleep(100 * time.Millisecond)
		if ready() {
			return nil
		}
		if pid() == 0 {
			break
		}
	}
	cmd.Process.Kill()
	return fmt.Errorf("Xray did not become ready. Check the private log at %s", state("xray.log"))
}
func stop() error {
	if p := pid(); p > 0 {
		if err := syscall.Kill(p, syscall.SIGTERM); err != nil {
			return err
		}
		for i := 0; i < 50 && pid() == p; i++ {
			time.Sleep(100 * time.Millisecond)
		}
		if pid() == p {
			return errors.New("Xray did not stop")
		}
	}
	for _, s := range []string{"active", "active.json", "pid"} {
		os.Remove(state(s))
	}
	return nil
}
func route(c *exec.Cmd, proxy bool) {
	env := []string{}
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		switch strings.ToLower(k) {
		case "http_proxy", "https_proxy", "all_proxy", "no_proxy":
			continue
		}
		env = append(env, v)
	}
	if proxy {
		for k, v := range map[string]string{"HTTP_PROXY": httpProxy, "HTTPS_PROXY": httpProxy, "ALL_PROXY": "socks5h://" + socksAddr, "NO_PROXY": "localhost,127.0.0.1,::1"} {
			env = append(env, k+"="+v, strings.ToLower(k)+"="+v)
		}
	}
	c.Env = env
}
func runCommand(proxy bool, args ...string) error {
	if len(args) == 0 {
		return errors.New("missing command")
	}
	if proxy {
		if e := requireProxy(); e != nil {
			return e
		}
	}
	c := exec.Command(args[0], args[1:]...)
	route(c, proxy)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}
