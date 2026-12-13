package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeGitHub struct {
	sums     string // the name of the sums asset, empty: SHA256SUMS
	ts       *httptest.Server
	deb      []byte
	badSum   bool
	noDigest bool
	hits     atomic.Int32
}

func (g *fakeGitHub) sumsName() string {
	if g.sums != "" {
		return g.sums
	}
	return "SHA256SUMS"
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func newGitHub(t *testing.T) *fakeGitHub {
	g := &fakeGitHub{deb: []byte("not really a deb, but the bytes the sum covers")}
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/releases", func(w http.ResponseWriter, r *http.Request) {
		g.hits.Add(1)
		digest := "sha256:" + sum(g.deb)
		if g.badSum {
			digest = "sha256:" + strings.Repeat("0", 64)
		}
		if g.noDigest {
			digest = ""
		}
		base := g.ts.URL
		rel := func(tag string, pre bool, name string, day int) map[string]any {
			return map[string]any{"tag_name": tag, "prerelease": pre, "draft": false, "published_at": time.Date(2026, 12, day, 10, 0, 0, 0, time.UTC),
				"assets": []map[string]any{
					{"name": name, "size": len(g.deb), "digest": digest, "browser_download_url": base + "/dl/" + name},
					{"name": g.sumsName(), "size": 90, "browser_download_url": base + "/dl/SHA256SUMS"},
				}}
		}
		json.NewEncoder(w).Encode([]any{
			rel("pbs-v1.0.0", false, "ugreen-nas-control-pbs_1.0.0_amd64.deb", 1),
			rel("pve-v1.1.0", false, "ugreen-nas-control-pve_1.1.0_amd64.deb", 9),
			rel("pbs-v1.1.0", false, "ugreen-nas-control-pbs_1.1.0_amd64.deb", 8),
			rel(NextTag, true, "ugreen-nas-control-pbs_1.1.0+next.12_amd64.deb", 10),
		})
	})
	mux.HandleFunc("/dl/SHA256SUMS", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  ugreen-nas-control-pbs_1.1.0_amd64.deb\n", sum(g.deb))
	})
	mux.HandleFunc("/dl/", func(w http.ResponseWriter, r *http.Request) { w.Write(g.deb) })
	g.ts = httptest.NewTLSServer(mux)
	t.Cleanup(g.ts.Close)
	return g
}

func (g *fakeGitHub) client(t *testing.T, run Runner) Client {
	return Client{Repo: "o/r", API: g.ts.URL, Flavor: "pbs", HTTP: g.ts.Client(), Dir: t.TempDir(), Run: run, ExtraHosts: []string{"127.0.0.1"}, GuiState: "/var/lib/x/gui"}
}

func okRun(pkg, ver string) Runner {
	return func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "dpkg-deb" {
			return []byte("Package: " + pkg + "\nVersion: " + ver + "\nArchitecture: amd64\n"), nil
		}
		return nil, nil
	}
}

func TestLatestPicksTheProductAndTheChannel(t *testing.T) {
	g := newGitHub(t)
	c := g.client(t, nil)
	st, err := c.Latest(context.Background(), Stable)
	if err != nil || st.Version != "1.1.0" || st.Tag != "pbs-v1.1.0" || st.SHA256 != sum(g.deb) {
		t.Errorf("stable for pbs is pbs-v1.1.0, not the newer pve release: %+v %v", st, err)
	}
	nx, err := c.Latest(context.Background(), Next)
	if err != nil || nx.Version != "1.1.0+next.12" || nx.Channel != Next {
		t.Errorf("next: %+v %v", nx, err)
	}
	c.Flavor = "pve"
	if p, err := c.Latest(context.Background(), Stable); err != nil || p.Version != "1.1.0" || !strings.Contains(p.Name, "pve") {
		t.Errorf("pve: %+v %v", p, err)
	}
	if _, err := c.Latest(context.Background(), Next); err == nil {
		t.Error("the next prerelease has no pve package in this fake: that is an error, not a guess")
	}
}

func TestSumFromFileWhenThereIsNoDigest(t *testing.T) {
	g := newGitHub(t)
	g.noDigest = true
	st, err := g.client(t, nil).Latest(context.Background(), Stable)
	if err != nil || st.SHA256 != sum(g.deb) {
		t.Errorf("the SHA256SUMS asset gives the sum: %+v %v", st, err)
	}
	nx, _ := g.client(t, nil).Latest(context.Background(), Next)
	if nx.SHA256 != "" {
		t.Errorf("without a digest and without a line in the sums there is no sum: %q", nx.SHA256)
	}
}

func TestSumsFileOfAStableRelease(t *testing.T) {
	g := newGitHub(t)
	g.noDigest = true
	g.sums = "SHA256SUMS-pbs" // how the stable releases name it
	st, err := g.client(t, nil).Latest(context.Background(), Stable)
	if err != nil || st.SHA256 != sum(g.deb) {
		t.Errorf("the sums file of a stable release is found too: %+v %v", st, err)
	}
}

func TestDownloadVerifies(t *testing.T) {
	g := newGitHub(t)
	c := g.client(t, okRun("ugreen-nas-control-pbs", "1.1.0"))
	rel, _ := c.Latest(context.Background(), Stable)
	path, err := c.Download(context.Background(), rel, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != string(g.deb) {
		t.Error("the file is the download")
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("the package is private to root: %v", fi.Mode())
	}

	bad := rel
	bad.SHA256 = strings.Repeat("a", 64)
	if _, err := c.Download(context.Background(), bad, nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("a wrong sum is refused: %v", err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("a refused download leaves no file")
	}
	for name, mod := range map[string]func(*Release){
		"another host": func(r *Release) { r.URL = "https://evil.example/x.deb" },
		"plain http":   func(r *Release) { r.URL = strings.Replace(r.URL, "https://", "http://", 1) },
		"other name":   func(r *Release) { r.Name = "../evil.deb" },
		"no sum":       func(r *Release) { r.SHA256 = "" },
		"too large":    func(r *Release) { r.Size = MaxSize + 1 },
		"size differs": func(r *Release) { r.Size = r.Size + 5 },
	} {
		r := rel
		mod(&r)
		if _, err := c.Download(context.Background(), r, nil); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	// the control data of the package is checked as well
	for _, w := range []Runner{okRun("some-other-package", "1.1.0"), okRun("ugreen-nas-control-pbs", "9.9.9"), okRun("ugreen-nas-control-pve", "1.1.0")} {
		c2 := g.client(t, w)
		if _, err := c2.Download(context.Background(), rel, nil); err == nil {
			t.Error("a package with other control data is refused")
		}
	}
}

func TestRedirectOnlyToGitHub(t *testing.T) {
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("x")) }))
	defer other.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL+"/x", http.StatusFound) })
	ts := httptest.NewTLSServer(mux)
	defer ts.Close()
	c := Client{API: ts.URL}
	hc := c.http()
	if hc.CheckRedirect == nil {
		t.Fatal("the default client checks redirects")
	}
	req, _ := http.NewRequest("GET", "https://evil.example/", nil)
	if err := hc.CheckRedirect(req, nil); err == nil {
		t.Error("a redirect to a foreign host is refused")
	}
	req, _ = http.NewRequest("GET", "https://objects.githubusercontent.com/x", nil)
	if err := hc.CheckRedirect(req, nil); err != nil {
		t.Errorf("GitHub's storage host is fine: %v", err)
	}
	req, _ = http.NewRequest("GET", "http://objects.githubusercontent.com/x", nil)
	if err := hc.CheckRedirect(req, nil); err == nil {
		t.Error("plain http is refused")
	}
}

func TestInstallStartsATransientUnit(t *testing.T) {
	g := newGitHub(t)
	var calls [][]string
	run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		return okRun("ugreen-nas-control-pbs", "1.1.0")(ctx, name, args...)
	}
	c := g.client(t, run)
	rel, _ := c.Latest(context.Background(), Stable)
	if err := c.Install(context.Background(), rel, nil, nil); err != nil {
		t.Fatal(err)
	}
	last := calls[len(calls)-1]
	if last[0] != "systemd-run" || last[len(last)-3] != "/bin/sh" || last[len(last)-2] != "-c" {
		t.Fatalf("the install runs in a transient unit: %v", last)
	}
	script := last[len(last)-1]
	for _, want := range []string{"dpkg -i '" + filepath.Join(c.Dir, rel.Name) + "'", "-gui-install", "systemctl restart ugreen-nas-control-proxmox", "rm -f"} {
		if !strings.Contains(script, want) {
			t.Errorf("the script lacks %q:\n%s", want, script)
		}
	}
	if !strings.Contains(strings.Join(last, " "), "--unit=ugreen-nas-update") {
		t.Error("the unit has a fixed name, so two installs cannot run at once")
	}
}

func TestManagerStateAndSwitch(t *testing.T) {
	g := newGitHub(t)
	var started atomic.Int32
	run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "systemd-run" {
			started.Add(1)
		}
		return okRun("ugreen-nas-control-pbs", "1.1.0+next.12")(ctx, name, args...)
	}
	m := &Manager{Client: g.client(t, run), Current: "1.0.0", Enabled: true, TTL: time.Hour}
	st := m.State(context.Background())
	if st.Channel != Stable || st.Stable == nil || st.Next == nil || !st.UpdateOnThis || st.Error != "" {
		t.Errorf("on 1.0.0 stable a newer stable exists: %+v", st)
	}
	m.State(context.Background())
	if g.hits.Load() != 1 {
		t.Errorf("the answer is kept for the TTL, GitHub was asked %d times", g.hits.Load())
	}
	// switch to next: the package of the test channel is downloaded and installed
	g.deb = []byte("the next build")
	m.Refresh(context.Background())
	if err := m.Switch(Next); err != nil {
		t.Fatal(err)
	}
	if err := m.Switch(Stable); err == nil {
		t.Error("a second switch while one runs is refused")
	}
	for i := 0; i < 100 && started.Load() == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if started.Load() != 1 {
		t.Fatalf("the installation did not start: %+v", m.State(context.Background()))
	}
	if st := m.State(context.Background()); st.Busy != "installing" {
		t.Errorf("after the hand-over the page waits for the restart: %+v", st)
	}
	off := &Manager{Client: g.client(t, run), Current: "1.0.0", Enabled: false, TTL: time.Hour}
	off.Refresh(context.Background())
	if err := off.Switch(Next); err == nil {
		t.Error("with updates switched off nothing is installed")
	}
	if err := (&Manager{Client: g.client(t, run), Enabled: true}).Switch(Next); err == nil {
		t.Error("without a known package nothing is installed")
	}
}

func TestStateErrorWhenGitHubIsNotReachable(t *testing.T) {
	ts := httptest.NewTLSServer(http.NotFoundHandler())
	defer ts.Close()
	m := &Manager{Client: Client{Repo: "o/r", API: ts.URL, Flavor: "pbs", HTTP: ts.Client()}, Current: "1.0.0", Enabled: true, TTL: time.Hour}
	st := m.State(context.Background())
	if st.Error == "" || !strings.Contains(st.Error, "public") || st.Stable != nil {
		t.Errorf("a 404 says the repository may be private: %+v", st)
	}
}

func TestProgressAndStages(t *testing.T) {
	g := newGitHub(t)
	c := g.client(t, okRun("ugreen-nas-control-pbs", "1.1.0"))
	rel, _ := c.Latest(context.Background(), Stable)
	var seen []int64
	if _, err := c.Download(context.Background(), rel, func(n int64) { seen = append(seen, n) }); err != nil {
		t.Fatal(err)
	}
	if len(seen) == 0 || seen[len(seen)-1] != rel.Size {
		t.Errorf("the progress ends at the size %d: %v", rel.Size, seen)
	}
	for i := 1; i < len(seen); i++ {
		if seen[i] < seen[i-1] {
			t.Errorf("the progress never goes back: %v", seen)
		}
	}
	// the script says what it is doing; the manager shows it
	script := c.Script("/x/y.deb")
	for _, want := range []string{"echo installing >", "echo restarting >", "/stage"} {
		if !strings.Contains(script, want) {
			t.Errorf("the script lacks %q:\n%s", want, script)
		}
	}
	m := &Manager{Client: c, Current: "1.0.0", Enabled: true, TTL: time.Hour, busy: "installing"}
	if st := m.State(context.Background()); st.Busy != "installing" {
		t.Errorf("no stage file yet: %+v", st)
	}
	os.WriteFile(filepath.Join(c.Dir, "stage"), []byte("restarting\n"), 0o600)
	if st := m.State(context.Background()); st.Busy != "restarting" {
		t.Errorf("the script is restarting the service: %+v", st)
	}
}

func TestCanonicalRepo(t *testing.T) {
	for in, want := range map[string]string{
		LegacyRepo: CurrentRepo,
		"Alexanderschubert/ugreen-nas-control-proxmox/": CurrentRepo,
		CurrentRepo:    CurrentRepo,
		"someone/fork": "someone/fork",
	} {
		if got := CanonicalRepo(in); got != want {
			t.Errorf("CanonicalRepo(%q) = %q, want %q", in, got, want)
		}
	}
}
