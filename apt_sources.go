package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Only rewrite recognized distribution archives. An arbitrary repository
// serving the same suite (e.g. Docker's noble repository) is not a match.
type sourceEditor struct {
	repository
	base, security string
	known          map[string]bool
	rows           []string
	mainFound      bool
}

func (r repository) editor(base, security, previous string) *sourceEditor {
	e := &sourceEditor{repository: r, base: base, security: security, known: map[string]bool{}}
	_, sec := r.official()
	for _, s := range append(r.candidates(""), sec, previous) {
		if s != "" {
			e.known[strings.TrimPrefix(s, "https://")] = true
		}
	}
	return e
}

func (e *sourceEditor) recognizes(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host, path := strings.ToLower(u.Host), strings.TrimRight(u.Path, "/")
	if e.known[host+path] {
		return true
	}
	if e.id == "ubuntu" {
		return (path == "/ubuntu" && (host == "archive.ubuntu.com" || strings.HasSuffix(host, ".archive.ubuntu.com") || host == "security.ubuntu.com")) ||
			(path == "/ubuntu-ports" && host == "ports.ubuntu.com")
	}
	return (path == "/debian" || path == "/debian-security") && (host == "security.debian.org" || host == "deb.debian.org" || strings.HasSuffix(host, ".debian.org"))
}

func (e *sourceEditor) destination(suite string) string {
	switch suite {
	case e.code, e.code + "-updates", e.code + "-backports", e.code + "-proposed":
		if suite == e.code {
			e.mainFound = true
		}
		return e.base
	case e.code + "-security":
		return e.security
	}
	return ""
}

var legacyLine = regexp.MustCompile(`^([ \t]*deb(?:-src)?[ \t]+(?:\[[^]]*\][ \t]+)?)([^ \t]+)[ \t]+([^ \t\r\n]+)`)

func (e *sourceEditor) rewrite(name, raw string) string {
	if strings.HasSuffix(name, ".list") {
		lines := strings.Split(raw, "\n")
		for i, line := range lines {
			m := legacyLine.FindStringSubmatch(line)
			if m == nil || !e.recognizes(m[2]) {
				continue
			}
			e.rows = append(e.rows, fmt.Sprintf("%s  %s  %s", name, m[2], m[3]))
			if to := e.destination(m[3]); to != "" && to != strings.TrimRight(m[2], "/") {
				lines[i] = m[1] + to + line[len(m[1])+len(m[2]):]
			}
		}
		return strings.Join(lines, "\n")
	}
	lines := strings.SplitAfter(raw, "\n")
	var out strings.Builder
	for i := 0; i < len(lines); {
		start := i
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			i++
		}
		if start < i {
			out.WriteString(e.stanza(name, lines[start:i]))
		}
		if i < len(lines) {
			out.WriteString(lines[i])
			i++
		}
	}
	return out.String()
}

// A deb822 stanza can serve both normal and security suites. Split it
// when necessary, carrying across Signed-By, Types, Components and options.
func (e *sourceEditor) stanza(name string, lines []string) string {
	original := strings.Join(lines, "")
	fields := map[string]string{}
	pos := map[string]int{}
	last := ""
	for i, line := range lines {
		if strings.HasPrefix(line, "#") {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			if last == "uris" || last == "suites" {
				return original
			}
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return original
		}
		last = strings.ToLower(k)
		if _, dup := pos[last]; dup {
			return original
		}
		fields[last] = strings.TrimSpace(v)
		pos[last] = i
	}
	if strings.EqualFold(fields["enabled"], "no") || fields["types"] == "" {
		return original
	}
	uri := fields["uris"]
	if len(strings.Fields(uri)) != 1 || !e.recognizes(uri) {
		return original
	}
	suites := strings.Fields(fields["suites"])
	if len(suites) == 0 {
		return original
	}
	e.rows = append(e.rows, fmt.Sprintf("%s  %s  %s", name, uri, fields["suites"]))
	groups := map[string][]string{}
	var order []string
	for _, suite := range suites {
		to := e.destination(suite)
		if to == "" || to == strings.TrimRight(uri, "/") {
			to = uri
		}
		if groups[to] == nil {
			order = append(order, to)
		}
		groups[to] = append(groups[to], suite)
	}
	if len(order) == 1 && order[0] == uri {
		return original
	}
	nl := "\n"
	if strings.Contains(original, "\r\n") {
		nl = "\r\n"
	}
	var blocks []string
	for _, to := range order {
		copyLines := append([]string(nil), lines...)
		copyLines[pos["uris"]] = "URIs: " + to + nl
		if len(order) > 1 {
			copyLines[pos["suites"]] = "Suites: " + strings.Join(groups[to], " ") + nl
		}
		blocks = append(blocks, strings.TrimRight(strings.Join(copyLines, ""), "\r\n"))
	}
	result := strings.Join(blocks, nl+nl)
	if strings.HasSuffix(original, "\n") {
		result += nl
	}
	return result
}
