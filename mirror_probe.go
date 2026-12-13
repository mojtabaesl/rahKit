package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

type repository struct{ id, code, arch string }

func (r repository) official() (base, security string) {
	if r.id == "debian" {
		return "https://deb.debian.org/debian", "https://deb.debian.org/debian-security"
	}
	if r.arch == "arm64" {
		return "https://ports.ubuntu.com/ubuntu-ports", "https://ports.ubuntu.com/ubuntu-ports"
	}
	return "https://archive.ubuntu.com/ubuntu", "https://security.ubuntu.com/ubuntu"
}

// These are candidates, never assumed reachable from a given VPS.
func (r repository) candidates(region string) []string {
	base, _ := r.official()
	ir := []string{
		"https://ubuntu.shatel.ir/ubuntu", "https://mirror.arvancloud.ir/ubuntu",
		"https://ubuntu.pishgaman.net/ubuntu", "https://mirror.iranserver.com/ubuntu",
		"https://ubuntu.pars.host", "https://ir.ubuntu.sindad.cloud/ubuntu",
		"https://ubuntu.mobinhost.com/ubuntu", "https://ubuntu.parsvds.com/ubuntu",
		"https://mirror.aminidc.com/ubuntu", "https://ir.archive.ubuntu.com/ubuntu",
	}
	world := []string{base, "https://mirror.math.princeton.edu/pub/ubuntu",
		"https://mirror.umd.edu/ubuntu", "https://mirror.clarkson.edu/ubuntu",
		"https://mirror.csclub.uwaterloo.ca/ubuntu", "https://mirror.leaseweb.com/ubuntu",
		"https://ftp.fau.de/ubuntu", "https://mirror.netcologne.de/ubuntu",
		"https://mirror.init7.net/ubuntu", "https://mirror.kumi.systems/ubuntu",
		"https://mirror.ox.ac.uk/sites/archive.ubuntu.com/ubuntu"}
	if r.id == "debian" {
		ir = []string{"https://mirror.famaserver.com/debian", "https://mirror.arvancloud.ir/debian", "https://mirror.iranserver.com/debian"}
		world = []string{base, "https://ftp.debian.org/debian", "https://mirror.leaseweb.com/debian", "https://ftp.fau.de/debian", "https://mirrors.kernel.org/debian"}
	} else if r.arch == "arm64" {
		ir = []string{"https://mirror.arvancloud.ir/ubuntu-ports", "https://mirror.iranserver.com/ubuntu-ports"}
		world = []string{base, "https://mirrors.tuna.tsinghua.edu.cn/ubuntu-ports", "https://mirrors.ustc.edu.cn/ubuntu-ports"}
	}
	switch region {
	case "--iran":
		return ir
	case "--international":
		return world
	}
	return append(ir, world...)
}

var validBase = regexp.MustCompile(`^https://[a-zA-Z0-9.-]+(:[0-9]+)?(/[a-zA-Z0-9._/-]+)?$`)

func cleanBase(s string) (string, error) {
	s = strings.TrimRight(s, "/")
	u, err := url.Parse(s)
	if err != nil || !validBase.MatchString(s) || u.Hostname() == "" || strings.Contains(u.Path, "..") {
		return "", errors.New("expected an HTTPS mirror root without credentials, query or fragment")
	}
	return s, nil
}

type mirrorScore struct {
	base    string
	latency time.Duration
	rate    float64
	err     error
}
type mirrorClient struct {
	repository
	http *http.Client
}

func newMirrorClient(r repository) mirrorClient {
	c := client(false)
	c.Timeout = 10 * time.Second
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 4 {
			return errors.New("unsafe or excessive redirects")
		}
		return nil
	}
	return mirrorClient{r, c}
}

// Check that the response looks like the right distribution and suite.
// Only APT can authenticate it against the server's configured signing keys.
func (c mirrorClient) release(base, suffix string) (time.Duration, error) {
	start := time.Now()
	resp, err := c.http.Get(base + "/dists/" + c.code + suffix + "/InRelease")
	if err != nil {
		return 0, fmt.Errorf("%s%s unreachable", c.code, suffix)
	}
	defer resp.Body.Close()
	latency := time.Since(start)
	if resp.StatusCode != 200 {
		return 0, fmt.Errorf("%s%s HTTP %d", c.code, suffix, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, errors.New("metadata read failed")
	}
	fields := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "SHA256:") {
			break
		}
		if k, v, ok := strings.Cut(line, ": "); ok {
			fields[k] = strings.TrimSpace(v)
		}
	}
	code := c.code
	if c.id == "debian" {
		code += suffix
	}
	if !bytes.HasPrefix(b, []byte("-----BEGIN PGP SIGNED MESSAGE-----")) ||
		!bytes.Contains(b, []byte("-----END PGP SIGNATURE-----")) ||
		!strings.EqualFold(fields["Origin"], c.id) || fields["Codename"] != code ||
		(c.id == "ubuntu" && fields["Suite"] != code+suffix) ||
		!strings.Contains(" "+fields["Architectures"]+" ", " "+c.arch+" ") {
		return 0, fmt.Errorf("invalid metadata for %s%s/%s", c.code, suffix, c.arch)
	}
	return latency, nil
}

const sampleBytes = 1 << 20

func (c mirrorClient) probe(base string) mirrorScore {
	score := mirrorScore{base: base}
	score.latency, score.err = c.release(base, "")
	if score.err != nil {
		return score
	}
	if _, score.err = c.release(base, "-updates"); score.err != nil {
		return score
	}
	path := base + "/dists/" + c.code + "/main/binary-" + c.arch + "/Packages.xz"
	req, err := http.NewRequest(http.MethodGet, path, nil)
	if err != nil {
		score.err = err
		return score
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", sampleBytes-1))
	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		score.err = errors.New("index unreachable")
		return score
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 && resp.StatusCode != 206 {
		score.err = fmt.Errorf("index HTTP %d", resp.StatusCode)
		return score
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, sampleBytes))
	elapsed := time.Since(start)
	if err != nil || len(b) < 64<<10 || !bytes.HasPrefix(b, []byte("\xfd7zXZ\x00")) {
		score.err = errors.New("invalid or short index")
		return score
	}
	score.rate = float64(len(b)) / elapsed.Seconds()
	return score
}

func (c mirrorClient) rank(region string) []mirrorScore {
	urls := c.candidates(region)
	fmt.Printf("Testing %d mirrors directly for %s %s / %s (up to 1 MiB per index)…\n", len(urls), c.id, c.code, c.arch)
	results := make(chan mirrorScore, len(urls))
	slots := make(chan struct{}, 4)
	for _, base := range urls {
		go func() {
			slots <- struct{}{}
			results <- c.probe(base)
			<-slots
		}()
	}
	var all, passed []mirrorScore
	live := interactive()
	for range urls {
		all = append(all, <-results)
		if live {
			fmt.Printf("\r  Checked %d/%d mirrors…", len(all), len(urls))
		}
	}
	if live {
		fmt.Print("\r\033[K")
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.rate == b.rate {
			return a.latency < b.latency
		}
		return a.rate > b.rate
	})
	fmt.Printf("     %-54s %9s  %s\n", "Mirror", "Response", "Speed")
	for _, s := range all {
		if s.err != nil {
			fmt.Printf("  –  %-54s %s\n", s.base, s.err)
			continue
		}
		passed = append(passed, s)
		fmt.Printf("%3d  %-54s %9s  %.0f KiB/s\n", len(passed), s.base, s.latency.Round(time.Millisecond), s.rate/1024)
	}
	if len(passed) > 0 {
		fmt.Println("Fastest measured mirror:", passed[0].base)
	}
	return passed
}

func (c mirrorClient) security(base string) (string, error) {
	_, official := c.official()
	if c.id == "ubuntu" && base != official {
		if _, err := c.release(base, "-security"); err == nil {
			return base, nil
		}
	}
	if _, err := c.release(official, "-security"); err != nil {
		return "", fmt.Errorf("security repository %s failed: %w", official, err)
	}
	return official, nil
}
