package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdate(t *testing.T) {
	const script = `set -eu
dest="$RAHKIT_PREFIX/lib/rahKit/v99.10.0"
mkdir -p "$dest"
touch "$dest/rahkit"
ln -sfn "$dest/rahkit" "$RAHKIT_PREFIX/bin/rahkit"
`
	const curl = `#!/bin/sh
for url do :; done
case "$url" in
 https://api.github.com/repos/mojtabaesl/rahKit/releases/latest) printf '%s' "$METADATA";;
 https://github.com/mojtabaesl/rahKit/releases/download/v99.10.0/install.sh) printf '%s' "$SCRIPT";;
 *) exit 2;;
esac
`
	for _, tc := range []struct {
		name, tag, answer string
		args              []string
		fail, installed   bool
	}{
		{"current", version, "y\n", nil, false, false},
		{"older", "v0.0.1", "y\n", nil, false, false},
		{"invalid", "v1.0.0-beta", "y\n", nil, true, false},
		{"check", "v99.10.0", "y\n", []string{"--check"}, false, false},
		{"cancel", "v99.10.0", "\n", nil, false, false},
		{"corrupt", "v99.10.0", "yes\n", nil, true, false},
		{"upgrade", "v99.10.0", "Y\n", []string{"--direct"}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := isolatedInstall(t, true)
			bin := filepath.Join(base, "bin")
			if err := os.WriteFile(filepath.Join(bin, "curl"), []byte(curl), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+":/bin:/usr/bin")
			t.Setenv("SCRIPT", script)
			t.Setenv("METADATA", fmt.Sprintf(`{"tag_name":%q,"assets":[{"name":"install.sh","digest":"sha256:%x"}]}`, tc.tag, sha256.Sum256([]byte(script))))
			if tc.name == "corrupt" {
				t.Setenv("SCRIPT", script+"\n")
			}
			changed, err := update(tc.args, bufio.NewReader(strings.NewReader(tc.answer)))
			if changed != tc.installed || (err != nil) != tc.fail {
				t.Fatalf("changed=%v error=%v", changed, err)
			}
			target, err := os.Readlink(filepath.Join(bin, "rahkit"))
			want := local("rahkit")
			if tc.installed {
				want = filepath.Join(base, "lib", "rahKit", tc.tag, "rahkit")
			}
			if err != nil || target != want {
				t.Fatalf("link %q %v", target, err)
			}
			expectFile(t, state("profiles/main.json"), true)
		})
	}
}

func TestChooseConnection(t *testing.T) {
	testHome(t)
	for _, key := range []string{"1", "2", "0", ""} {
		direct, back, err := chooseConnection(false, func(string) string { return key })
		if direct != (key == "2") || back != (key == "0" || key == "") || (err != nil) != (key == "1") {
			t.Fatalf("key %q direct=%t back=%t err=%v", key, direct, back, err)
		}
	}
}
