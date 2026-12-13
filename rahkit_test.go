package main

import (
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func testHome(t *testing.T) {
	t.Helper()
	old := home
	home = t.TempDir()
	t.Cleanup(func() { home = old })
	if e := os.MkdirAll(state("profiles"), 0700); e != nil {
		t.Fatal(e)
	}
}
func TestShareLinks(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	v := "vless://" + id + "@example.org:443?"
	enc := base64.RawURLEncoding.EncodeToString
	cases := []string{
		v + "security=tls&type=ws&path=%2Fa%3Fb%3Dc&host=example.org#hello",
		v + "security=reality&sni=example.org&pbk=CVtYcMOjUpP_obiCVM_AkBqFUJysgKV45TgRj2dr8II&sid=1234&flow=xtls-rprx-vision",
		v + "security=tls&type=grpc&serviceName=test",
		v + "security=tls&type=xhttp&path=%2Fstream",
		"trojan://p%40ss@example.org:443",
		"ss://" + enc([]byte("aes-256-gcm:password")) + "@[2001:db8::1]:8388",
		"ss://" + enc([]byte("aes-256-gcm:p@ss@example.org:8388")),
		"vmess://" + enc([]byte(`{"id":"`+id+`","add":"example.org","port":443,"net":"ws","tls":"tls"}`)),
	}
	for i, s := range cases {
		b, e := configuration(s)
		if e != nil {
			t.Fatalf("case %d: %v", i, e)
		}
		if strings.Count(string(b), "127.0.0.1") != 2 {
			t.Fatal("expected localhost only")
		}
		if i == 0 && !strings.Contains(string(b), "/a?b=c") {
			t.Fatal("path decoding")
		}
		if bin := os.Getenv("XRAY_TEST"); bin != "" {
			p := filepath.Join(t.TempDir(), "test.json")
			if e = save(p, b); e != nil {
				t.Fatal(e)
			}
			out, e := exec.Command(bin, "run", "-test", "-config", p).CombinedOutput()
			if e != nil {
				t.Errorf("case %d: %s", i, out)
			}
		}
	}
}
func TestBadInput(t *testing.T) {
	for _, s := range []string{"ss://bad", "ss://abc@x:123?plugin=bad", "vless://secret@x:0", "vless://secret@x:1?security=reality", "vless://secret@x:443?type=bad", "trojan://secret@%bad:port", "vmess://***", "{}"} {
		_, e := configuration(s)
		if e == nil || strings.Contains(e.Error(), "secret") {
			t.Fatalf("bad error: %v", e)
		}
	}
	if _, e := profile("../escape"); e == nil {
		t.Fatal("path traversal")
	}
}
func TestRawOverridesInbounds(t *testing.T) {
	b, e := configuration(`{"inbounds":[{"listen":"0.0.0.0"}],"outbounds":[{"protocol":"trojan","settings":{}}]}`)
	if e != nil || !json.Valid(b) || strings.Contains(string(b), "0.0.0.0") {
		t.Fatal("untrusted listener retained")
	}
}
func TestProxyEnvironment(t *testing.T) {
	testHome(t)
	t.Setenv("HTTP_PROXY", "oldvalue")
	t.Setenv("no_proxy", "*")
	cmd := exec.Command("true")
	route(cmd, true)
	env := "\n" + strings.Join(cmd.Env, "\n") + "\n"
	for _, s := range []string{"https_proxy=" + httpProxy, "ALL_PROXY=socks5h://" + socksAddr, "HTTP_PROXY=" + httpProxy} {
		if !strings.Contains(env, "\n"+s+"\n") {
			t.Fatal(s)
		}
	}
	if strings.Contains(env, "oldvalue") || strings.Contains(env, "no_proxy=*") {
		t.Fatal("inherited overrides")
	}
	if runCommand(true, "true") == nil {
		t.Fatal("ran while stopped")
	}
}
func TestImages(t *testing.T) {
	testHome(t)
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	mock := `#!/bin/sh
case "$1 $2" in
 "image save") printf '%s' "$3" ;;
 "image load") gzip -dc "$4" > "$TESTDIR/loaded" ;;
 "compose -f") printf 'nginx:alpine\nredis:7\n' ;;
 *) exit 1 ;;
esac
`
	t.Setenv("TESTDIR", home)
	if e := os.WriteFile(local("docker"), []byte(mock), 0700); e != nil {
		t.Fatal(e)
	}
	refs, e := imageList([]string{"-f", "example.yml"})
	if e != nil || len(refs) != 2 {
		t.Fatal(refs, e)
	}
	file := local("bundle.tar.gz")
	if e = images("export", []string{file, "nginx:alpine"}); e != nil {
		t.Fatal(e)
	}
	f, e := os.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	gz, e := gzip.NewReader(f)
	if e != nil {
		t.Fatal(e)
	}
	b, e := io.ReadAll(gz)
	if e != nil || string(b) != "nginx:alpine" {
		t.Fatal(e)
	}
	if e = images("import", []string{file}); e != nil || read(local("loaded")) != "nginx:alpine" {
		t.Fatal(e)
	}
	if e = exportDocker(file, refs); e == nil {
		t.Fatal("overwrote archive")
	}
	if e = save(file, []byte("corrupt")); e != nil {
		t.Fatal(e)
	}
	if images("import", []string{file}) == nil {
		t.Fatal("accepted corrupt file")
	}
	if e = images("pull", []string{"--help"}); e == nil {
		t.Fatal("flag injection")
	}
}
func TestSources(t *testing.T) {
	if !strings.Contains(sourceList("debian", "bookworm", "https://mirror.example", "https://deb.debian.org/debian-security"), "bookworm-security main") {
		t.Fatal("missing security")
	}
	if !strings.Contains(sourceList("ubuntu", "noble", "https://mirror.example", "https://security.ubuntu.com/ubuntu"), "noble-updates main restricted universe") {
		t.Fatal("missing universe")
	}
}
