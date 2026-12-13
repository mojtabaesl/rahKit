package main

import (
	"os"
	"testing"
	"time"
)

// Optional read-only check. No local APT commands are executed.
func TestOfficialArchives(t *testing.T) {
	if os.Getenv("RAHKIT_LIVE_MIRRORS") != "1" {
		t.Skip("set RAHKIT_LIVE_MIRRORS=1 to test public repositories")
	}
	for _, r := range []repository{{"ubuntu", "noble", "amd64"}, {"debian", "bookworm", "amd64"}} {
		t.Run(r.id, func(t *testing.T) {
			t.Parallel()
			c := newMirrorClient(r)
			c.http.Timeout = 20 * time.Second
			base, sec := r.official()
			s := c.probe(base)
			if s.err != nil {
				t.Error(s.err)
			} else {
				t.Logf("%s response %s, %.0f KiB/s", base, s.latency, s.rate/1024)
			}
			if _, err := c.release(sec, "-security"); err != nil {
				t.Error(err)
			}
		})
	}
}
