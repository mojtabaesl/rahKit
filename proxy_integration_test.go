package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Optional real client → local Shadowsocks server → HTTP origin test.
// It uses the two default ports, so run on a host with rahKit stopped.
func TestXrayLoopback(t *testing.T) {
	bin := os.Getenv("XRAY_LOOPBACK_TEST")
	if bin == "" {
		t.Skip("set XRAY_LOOPBACK_TEST to a native Xray binary")
	}
	if listening(httpAddr) || listening(socksAddr) {
		t.Fatal("test requires free proxy ports")
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "rahkit-test") }))
	defer target.Close()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	startLocal := func(b []byte, addr string) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "xray.json")
		if err := save(path, b); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bin, "run", "-config", path)
		cmd.Stderr = os.Stderr
		cmd.Stdout = os.Stdout
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
		for i := 0; i < 60; i++ {
			if listening(addr) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("listener unavailable", addr)
	}
	key := make([]byte, 24)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	password := base64.RawURLEncoding.EncodeToString(key)
	targetPort := target.Listener.Addr().(*net.TCPAddr).Port
	startLocal([]byte(fmt.Sprintf(`{"inbounds":[{"listen":"127.0.0.1","port":%d,"protocol":"shadowsocks","settings":{"method":"aes-256-gcm","password":"%s","network":"tcp"}}],"outbounds":[{"protocol":"freedom","settings":{"finalRules":[{"action":"allow","ip":["127.0.0.1"],"port":%d},{"action":"block"}]}}]}`, port, password, targetPort)), fmt.Sprintf("127.0.0.1:%d", port))
	b, err := configuration(fmt.Sprintf("ss://%s@127.0.0.1:%d", base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:"+password)), port))
	if err != nil {
		t.Fatal(err)
	}
	startLocal(b, httpAddr)
	for _, proxy := range []string{httpProxy, "socks5://" + socksAddr} {
		u, _ := url.Parse(proxy)
		client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}}
		resp, err := client.Get(target.URL)
		if err != nil {
			t.Error(err)
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || string(body) != "rahkit-test" {
			t.Errorf("%s unexpected response %s %v", proxy, resp.Status, err)
		}
	}
}
