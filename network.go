package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

var dnsList = []string{"178.22.122.100", "185.51.200.2", "185.55.226.26", "185.55.225.25", "1.1.1.1", "8.8.8.8", "9.9.9.9"}

type result struct {
	label    string
	duration time.Duration
	hits     int
	detail   string
}

func benchmark(items []string, fn func(string) result) []result {
	ch := make(chan result, len(items))
	for _, item := range items {
		go func(s string) { ch <- fn(s) }(item)
	}
	var out []result
	for range items {
		out = append(out, <-ch)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.hits != b.hits {
			return a.hits > b.hits
		}
		return a.duration < b.duration
	})
	for i, r := range out {
		speed := "unreachable"
		if r.hits > 0 {
			speed = r.duration.Round(time.Millisecond).String()
		}
		fmt.Printf(" %2d   %-43s %-14s %s\n", i+1, r.label, speed, r.detail)
	}
	return out
}
func probeDNS(ip string) result {
	r := result{label: ip}
	addr := net.JoinHostPort(ip, "53")
	resolver := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}}
	for _, host := range []string{"github.com.", "registry-1.docker.io.", "deb.debian.org."} {
		t := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		ips, e := resolver.LookupIP(ctx, "ip4", host)
		cancel()
		if e != nil {
			continue
		}
		for _, a := range ips {
			if a.IsGlobalUnicast() && !a.IsPrivate() {
				r.hits++
				r.duration += time.Since(t)
				break
			}
		}
	}
	if r.hits > 0 {
		r.duration /= time.Duration(r.hits)
	}
	r.detail = fmt.Sprintf("%d/3 public answers", r.hits)
	return r
}
func dns(args []string) error {
	if len(args) == 0 || args[0] == "test" {
		list := dnsList
		if len(args) > 1 {
			list = args[1:]
		}
		for _, ip := range list {
			if net.ParseIP(ip) == nil {
				return errors.New("invalid resolver IP")
			}
		}
		benchmark(list, probeDNS)
		return nil
	}
	if len(args) >= 2 && regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`).MatchString(args[1]) {
		if args[0] == "reset" && len(args) == 2 {
			return runCommand(false, "resolvectl", "revert", args[1])
		}
		if args[0] == "set" && len(args) > 2 {
			for _, ip := range args[2:] {
				if net.ParseIP(ip) == nil {
					return errors.New("invalid DNS IP")
				}
			}
			return runCommand(false, append([]string{"resolvectl", "dns"}, args[1:]...)...)
		}
	}
	return errors.New("dns [test [IP ...] | set INTERFACE IP ... | reset INTERFACE]")
}

func distro() (string, string, error) {
	vars := map[string]string{}
	for _, line := range strings.Split(read("/etc/os-release"), "\n") {
		k, v, _ := strings.Cut(line, "=")
		vars[k] = strings.Trim(v, "\"'")
	}
	id, code := vars["ID"], vars["VERSION_CODENAME"]
	if (id != "debian" && id != "ubuntu") || !regexp.MustCompile(`^[a-z]+$`).MatchString(code) {
		return "", "", errors.New("requires Ubuntu or Debian")
	}
	return id, code, nil
}
func client(proxy bool) *http.Client {
	t := &http.Transport{DisableKeepAlives: true}
	if proxy {
		u, _ := url.Parse(httpProxy)
		t.Proxy = http.ProxyURL(u)
	}
	return &http.Client{Timeout: 7 * time.Second, Transport: t, CheckRedirect: func(req *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
}
func doctor() {
	fmt.Println("  HTTPS status                          Direct        Proxy")
	live := ready()
	type pair struct{ host, direct, proxied string }
	ch := make(chan pair, 5)
	targets := []string{"https://github.com/", "https://registry-1.docker.io/v2/", "https://auth.docker.io/", "https://download.docker.com/", "https://deb.debian.org/"}
	for _, u := range targets {
		go func(s string) {
			test := func(proxy bool) string {
				t := time.Now()
				resp, e := client(proxy).Head(s)
				if e != nil {
					return "failed"
				}
				resp.Body.Close()
				return fmt.Sprintf("%d %dms", resp.StatusCode, time.Since(t).Milliseconds())
			}
			p := pair{s, test(false), "off"}
			if live {
				p.proxied = test(true)
			}
			ch <- p
		}(u)
	}
	for range targets {
		p := <-ch
		fmt.Printf("  %-36s  %-12s  %s\n", p.host, p.direct, p.proxied)
	}
	fmt.Println("  HTTP 401 on /v2/ is a normal registry authentication challenge.")
	if _, e := exec.LookPath("docker"); e != nil {
		fmt.Println("  Docker CLI absent")
	}
}
