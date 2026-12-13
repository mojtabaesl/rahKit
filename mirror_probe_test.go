package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeTransport func(*http.Request) (*http.Response, error)

func (fn fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestMirrorProbe(t *testing.T) {
	c := newMirrorClient(noble)
	c.http.Transport = fakeTransport(func(req *http.Request) (*http.Response, error) {
		data := ""
		status := 200
		switch {
		case strings.HasSuffix(req.URL.Path, "/InRelease"):
			parts := strings.Split(req.URL.Path, "/")
			suite := parts[len(parts)-2]
			if req.URL.Host == "wrong.example" {
				suite = "jammy"
			}
			if req.URL.Host == "mirror.example" && suite == "noble-security" {
				status = 404
			}
			data = fmt.Sprintf("-----BEGIN PGP SIGNED MESSAGE-----\nOrigin: Ubuntu\nSuite: %s\nCodename: noble\nArchitectures: amd64 arm64\n-----END PGP SIGNATURE-----", suite)
		case strings.HasSuffix(req.URL.Path, "/noble/main/binary-amd64/Packages.xz"):
			if req.Header.Get("Range") != "bytes=0-1048575" {
				t.Error("missing download limit")
			}
			status = 206
			data = "\xfd7zXZ\x00" + strings.Repeat("x", sampleBytes)
			if req.URL.Host == "blocked.example" {
				data = strings.Repeat("<html>", 20000)
			}
		default:
			t.Fatalf("unexpected URL %s", req.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	if s := c.probe(exampleMirror); s.err != nil || s.rate <= 0 {
		t.Fatal(s)
	}
	for _, u := range []string{"https://wrong.example/ubuntu", "https://blocked.example/ubuntu"} {
		if s := c.probe(u); s.err == nil {
			t.Fatal("accepted", u)
		}
	}
	if sec, err := c.security(exampleMirror); err != nil || sec != exampleSecurity {
		t.Fatal(sec, err)
	}
}

func TestMirrorRegionAndURLs(t *testing.T) {
	for _, r := range []repository{noble, {"ubuntu", "jammy", "arm64"}, {"debian", "bookworm", "amd64"}} {
		ir, world := r.candidates("--iran"), r.candidates("--international")
		if len(ir) == 0 || len(world) == 0 || len(ir)+len(world) != len(r.candidates("")) {
			t.Fatal(r)
		}
		for _, u := range r.candidates("") {
			if _, err := cleanBase(u); err != nil || !r.editor("", "", "").recognizes(u) {
				t.Fatal(u)
			}
		}
	}
	for _, raw := range []string{"http://test.org", "https://name:secret@test.org", "https://test.org/\ntrusted=yes", "https://test.org/?x=1"} {
		if _, e := cleanBase(raw); e == nil {
			t.Fatal(raw)
		}
	}
}
