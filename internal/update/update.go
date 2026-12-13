// Package update lets the service switch between the stable releases and the test channel (the rolling prerelease built from the branch
// next), the way the Unraid plugin does. It asks the GitHub API for the releases, downloads one package from the release, checks its
// SHA-256 sum and the package's own control data and hands the installation to a transient systemd unit, which outlives the restart of the
// service. Nothing here runs unless the maintainer pressed the button on the About page (root@pam only).
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Release is one downloadable package of a channel.
type Release struct {
	Channel   Channel   `json:"channel"`
	Version   string    `json:"version"`
	Tag       string    `json:"tag"`
	Name      string    `json:"name"`      // the file name of the package
	URL       string    `json:"url"`       // browser_download_url of the package
	Size      int64     `json:"size"`      // bytes
	SHA256    string    `json:"sha256"`    // hex
	Published time.Time `json:"published"` // when the release was made
}

// MaxSize is the largest package the service downloads.
const MaxSize = 64 << 20

// Runner runs a program and gives its output; it is os/exec in production and a fake in tests.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// Client talks to GitHub.
type Client struct {
	Repo   string       // owner/name
	API    string       // https://api.github.com
	Flavor string       // pbs or pve
	HTTP   *http.Client // nil: a client that only follows redirects to GitHub hosts
	Dir    string       // where the package is kept until it is installed, /var/lib/ugreen-nas-control-proxmox/update
	Run    Runner
	// ExtraHosts are further hosts the download may come from; empty in production, set by tests.
	ExtraHosts []string
	// GuiState is the file that says the page was put into the Proxmox web interface; then the install script puts the new page in again.
	GuiState string
}

// NextTag is the tag of the rolling prerelease. The tag "next" cannot be used again: a release that had it was immutable.
const NextTag = "next-channel"

// LegacyRepo is the address before the repository moved; GitHub redirects it, and a service that still has it in -repo uses the new one directly.
const LegacyRepo = "alexanderschubert/ugreen-nas-control-proxmox"

// CurrentRepo is the repository the updates come from.
const CurrentRepo = "ugreen-nas-control/ugreen-nas-control-proxmox"

// CanonicalRepo maps the legacy address to the current one and leaves every other repository as it is.
func CanonicalRepo(repo string) string {
	if strings.EqualFold(strings.Trim(repo, "/"), LegacyRepo) {
		return CurrentRepo
	}
	return repo
}

var allowedHosts = []string{"github.com", "api.github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com"}

func (c Client) hostOK(h string) bool {
	h = strings.ToLower(strings.TrimSuffix(h, "."))
	for _, a := range append(append([]string{}, allowedHosts...), c.ExtraHosts...) {
		if h == a {
			return true
		}
	}
	return false
}

func (c Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 || req.URL.Scheme != "https" || !c.hostOK(req.URL.Hostname()) {
			return fmt.Errorf("redirect to %s refused", req.URL.Host)
		}
		return nil
	}}
}

func (c Client) get(ctx context.Context, u string, max int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ugreen-nas-control-proxmox")
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("GitHub does not find the releases (is the repository public?)")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errors.New("answer too large")
	}
	return b, nil
}

type ghAsset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
	URL    string `json:"browser_download_url"`
}

type ghRelease struct {
	Tag        string    `json:"tag_name"`
	Prerelease bool      `json:"prerelease"`
	Draft      bool      `json:"draft"`
	Published  time.Time `json:"published_at"`
	Assets     []ghAsset `json:"assets"`
}

// releases lists the newest releases of the repository, the newest first.
func (c Client) releases(ctx context.Context) ([]ghRelease, error) {
	b, err := c.get(ctx, fmt.Sprintf("%s/repos/%s/releases?per_page=30", c.API, c.Repo), 4<<20)
	if err != nil {
		return nil, err
	}
	var all []ghRelease
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, err
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Published.After(all[j].Published) })
	return all, nil
}

// Latest finds the newest package of a channel for this product.
func (c Client) Latest(ctx context.Context, ch Channel) (Release, error) {
	all, err := c.releases(ctx)
	if err != nil {
		return Release{}, err
	}
	return c.pick(ctx, all, ch)
}

func (c Client) pick(ctx context.Context, all []ghRelease, ch Channel) (Release, error) {
	pre, suf := "ugreen-nas-control-"+c.Flavor+"_", "_amd64.deb"
	for _, r := range all {
		if r.Draft {
			continue
		}
		switch ch {
		case Stable:
			if r.Prerelease || !strings.HasPrefix(r.Tag, c.Flavor+"-v") {
				continue
			}
		case Next:
			if !r.Prerelease || r.Tag != NextTag {
				continue
			}
		default:
			return Release{}, fmt.Errorf("unknown channel %q", ch)
		}
		for _, a := range r.Assets {
			if !strings.HasPrefix(a.Name, pre) || !strings.HasSuffix(a.Name, suf) {
				continue
			}
			ver := strings.TrimSuffix(strings.TrimPrefix(a.Name, pre), suf)
			if ChannelOf(ver) != ch || a.Size <= 0 || a.Size > MaxSize {
				continue
			}
			rel := Release{Channel: ch, Version: ver, Tag: r.Tag, Name: a.Name, URL: a.URL, Size: a.Size, Published: r.Published}
			if sum, ok := strings.CutPrefix(a.Digest, "sha256:"); ok && len(sum) == 64 {
				rel.SHA256 = strings.ToLower(sum)
			} else if sum := c.sumFromFile(ctx, r, a.Name); sum != "" {
				rel.SHA256 = sum
			}
			return rel, nil
		}
	}
	return Release{}, fmt.Errorf("no %s package for %s found", ch, c.Flavor)
}

// sumFromFile reads the SHA256SUMS asset of the release when GitHub gives no digest.
func (c Client) sumFromFile(ctx context.Context, r ghRelease, name string) string {
	for _, a := range r.Assets {
		// the next channel has one SHA256SUMS, a stable release SHA256SUMS-<product>
		if (a.Name != "SHA256SUMS" && !strings.HasPrefix(a.Name, "SHA256SUMS-")) || a.Size > 64<<10 {
			continue
		}
		b, err := c.get(ctx, a.URL, 64<<10)
		if err != nil {
			return ""
		}
		for _, l := range strings.Split(string(b), "\n") {
			f := strings.Fields(l)
			if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
				return strings.ToLower(f[0])
			}
		}
	}
	return ""
}

// check refuses a release that is not what the page promised.
func (c Client) check(rel Release) error {
	u, err := url.Parse(rel.URL)
	if err != nil || u.Scheme != "https" || !c.hostOK(u.Hostname()) {
		return errors.New("the download address is not a GitHub address")
	}
	if want := fmt.Sprintf("ugreen-nas-control-%s_%s_amd64.deb", c.Flavor, rel.Version); rel.Name != want || filepath.Base(rel.Name) != rel.Name {
		return fmt.Errorf("unexpected package name %q", rel.Name)
	}
	if len(rel.SHA256) != 64 {
		return errors.New("the release has no SHA-256 sum: refusing to install it")
	}
	if rel.Size <= 0 || rel.Size > MaxSize {
		return errors.New("unexpected package size")
	}
	return nil
}

// Download fetches the package, checks size and sum and the control data of the package itself, and returns the path of the file.
func (c Client) Download(ctx context.Context, rel Release, progress func(done int64)) (string, error) {
	if err := c.check(rel); err != nil {
		return "", err
	}
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(c.Dir, rel.Name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rel.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ugreen-nas-control-proxmox")
	resp, err := c.http().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download answered %s", resp.Status)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h, &counter{fn: progress}), io.LimitReader(resp.Body, rel.Size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	fail := func(e error) (string, error) { os.Remove(path); return "", e }
	if err != nil {
		return fail(err)
	}
	if n != rel.Size {
		return fail(fmt.Errorf("the download has %d bytes, the release says %d", n, rel.Size))
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != rel.SHA256 {
		return fail(errors.New("the SHA-256 sum of the download does not match the release"))
	}
	out, err := c.Run(ctx, "dpkg-deb", "-f", path, "Package", "Version", "Architecture")
	if err != nil {
		return fail(fmt.Errorf("the file is not a package: %w", err))
	}
	want := map[string]string{"Package": "ugreen-nas-control-" + c.Flavor, "Version": rel.Version, "Architecture": "amd64"}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if k, v, ok := strings.Cut(l, ": "); ok {
			if w, has := want[k]; has {
				if strings.TrimSpace(v) != w {
					return fail(fmt.Errorf("the package says %s: %s, expected %s", k, v, w))
				}
				delete(want, k)
			}
		}
	}
	if len(want) > 0 {
		return fail(errors.New("the package lacks control fields"))
	}
	return path, nil
}

// counter reports how many bytes were written.
type counter struct {
	n  int64
	fn func(int64)
}

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	if c.fn != nil {
		c.fn(c.n)
	}
	return len(p), nil
}

// Script is what the transient unit runs: install the package, put the page into the web interface again if it was there, restart the
// service, remove the file, and leave a line about the result for the page.
func (c Client) Script(path string) string {
	q := shellQuote(path)
	result := shellQuote(filepath.Join(c.Dir, "result"))
	gui := ""
	if c.GuiState != "" {
		gui = fmt.Sprintf("if [ -f %s ]; then /usr/bin/ugreen-nas-proxmox -gui-install || true; fi; ", shellQuote(c.GuiState))
	}
	stage := shellQuote(filepath.Join(c.Dir, "stage"))
	return fmt.Sprintf("echo installing > %s; if dpkg -i %s; then %secho restarting > %s; systemctl restart ugreen-nas-control-proxmox; echo ok > %s; else echo 'dpkg failed' > %s; fi; rm -f %s %s", stage, q, gui, stage, result, result, q, stage)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Install downloads the package and starts the installation in a transient unit that survives the restart of the service.
func (c Client) Install(ctx context.Context, rel Release, progress func(done int64), stage func(string)) error {
	path, err := c.Download(ctx, rel, progress)
	if err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(c.Dir, "result"))
	_ = os.Remove(filepath.Join(c.Dir, "stage"))
	if stage != nil {
		stage("installing")
	}
	if _, err := c.Run(ctx, "systemd-run", "--unit=ugreen-nas-update", "--collect", "--no-block", "/bin/sh", "-c", c.Script(path)); err != nil {
		os.Remove(path)
		return fmt.Errorf("cannot start the installation: %w", err)
	}
	return nil
}

// Result is what the last installation left: "ok", an error line or "" when there is none.
func (c Client) Result() string {
	b, err := os.ReadFile(filepath.Join(c.Dir, "result"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Stage is what the installation script says it is doing: "installing", "restarting" or "".
func (c Client) Stage() string {
	b, err := os.ReadFile(filepath.Join(c.Dir, "stage"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Manager keeps the answers of GitHub for a while and the state of a running installation, for the page.
type Manager struct {
	Client  Client
	Current string        // the version of this service
	Enabled bool          // false: the page shows the state but installs nothing
	TTL     time.Duration // how long an answer stays fresh
	mu      sync.Mutex
	stable  *Release
	next    *Release
	checked time.Time
	err     string
	busy    string // what is going on: "", "downloading", "verifying", "installing" or "restarting"
	done    int64  // bytes downloaded so far
	total   int64  // bytes to download
	failed  string
	target  string // the version being installed
}

// State is what the page shows.
type State struct {
	Enabled      bool     `json:"enabled"`
	Version      string   `json:"version"`
	Channel      Channel  `json:"channel"`
	Flavor       string   `json:"flavor"`
	Repo         string   `json:"repo"`
	Stable       *Release `json:"stable,omitempty"`
	Next         *Release `json:"next,omitempty"`
	Checked      int64    `json:"checked_at,omitempty"`
	Error        string   `json:"error,omitempty"`
	Busy         string   `json:"busy,omitempty"`
	Done         int64    `json:"done,omitempty"`   // bytes downloaded
	Total        int64    `json:"total,omitempty"`  // bytes to download
	Target       string   `json:"target,omitempty"` // the version being installed
	Failed       string   `json:"failed,omitempty"`
	LastResult   string   `json:"last_result,omitempty"`
	UpdateOnThis bool     `json:"update_available"` // a newer package exists on the channel this version is on
}

// State gives the current state; it asks GitHub when the last answer is older than the TTL and nobody is installing.
func (m *Manager) State(ctx context.Context) State {
	m.mu.Lock()
	stale := time.Since(m.checked) > m.TTL && m.busy == ""
	m.mu.Unlock()
	if stale {
		m.Refresh(ctx)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	busy := m.busy
	if busy == "installing" && m.Client.Stage() == "restarting" {
		busy = "restarting"
	}
	st := State{Enabled: m.Enabled, Version: m.Current, Channel: ChannelOf(m.Current), Flavor: m.Client.Flavor, Repo: m.Client.Repo, Stable: m.stable, Next: m.next,
		Error: m.err, Busy: busy, Done: m.done, Total: m.total, Target: m.target, Failed: m.failed, LastResult: m.Client.Result()}
	if !m.checked.IsZero() {
		st.Checked = m.checked.Unix()
	}
	switch st.Channel {
	case Stable:
		st.UpdateOnThis = m.stable != nil && Compare(m.stable.Version, m.Current) > 0
	case Next:
		st.UpdateOnThis = m.next != nil && Compare(m.next.Version, m.Current) > 0
	}
	return st
}

// Refresh asks GitHub for both channels.
func (m *Manager) Refresh(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	all, errAll := m.Client.releases(ctx)
	var st, nx Release
	var errS, errN error = errAll, errAll
	if errAll == nil {
		st, errS = m.Client.pick(ctx, all, Stable)
		nx, errN = m.Client.pick(ctx, all, Next)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.checked = time.Now()
	m.stable, m.next, m.err = nil, nil, ""
	if errS == nil {
		m.stable = &st
	}
	if errN == nil {
		m.next = &nx
	}
	switch {
	case errS != nil && errN != nil:
		m.err = errS.Error()
	case errS != nil && m.stable == nil:
		m.err = "stable: " + errS.Error()
	}
}

// Switch installs the latest package of a channel (also the other one: that is the switch). It returns at once; the work runs in the
// background and the page follows it through State.
func (m *Manager) Switch(ch Channel) error {
	if !m.Enabled {
		return errors.New("updates from the web interface are switched off (-update off)")
	}
	m.mu.Lock()
	if m.busy != "" {
		m.mu.Unlock()
		return errors.New("an update is already running")
	}
	var rel *Release
	if ch == Stable {
		rel = m.stable
	} else if ch == Next {
		rel = m.next
	}
	if rel == nil {
		m.mu.Unlock()
		return fmt.Errorf("no %s package known: check for updates first", ch)
	}
	r := *rel
	m.busy, m.failed, m.done, m.total, m.target = "downloading", "", 0, r.Size, r.Version
	m.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		err := m.Client.Install(ctx, r, func(n int64) {
			m.mu.Lock()
			m.done = n
			if n >= m.total && m.busy == "downloading" {
				m.busy = "verifying"
			}
			m.mu.Unlock()
		}, func(st string) {
			m.mu.Lock()
			m.busy = st
			m.mu.Unlock()
		})
		m.mu.Lock()
		defer m.mu.Unlock()
		if err != nil {
			m.busy, m.failed = "", err.Error()
			return
		}
		m.busy = "installing" // the service restarts; the new process starts with busy empty
	}()
	return nil
}
