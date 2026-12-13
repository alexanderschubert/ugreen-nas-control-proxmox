package server

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Auth lets the page reuse the login of Proxmox Backup Server or Proxmox VE: the browser sends the ticket cookie
// (cookies are shared between ports of one host), the service asks the local API whether the ticket is valid and who the user is.
// Reading needs a valid ticket; changing settings needs a user from Admins (root@pam by default).
type Auth struct {
	Kind   string               // "pbs" or "pve"
	API    string               // https://127.0.0.1:8007 (PBS) or :8006 (PVE)
	Admins []string             // user ids allowed to change settings
	Logf   func(string, ...any) // where a refused ticket is explained; nil logs nothing

	once   sync.Once
	client *http.Client
	mu     sync.Mutex
	cache  map[string]cached
}

type cached struct {
	user string
	ok   bool
	why  string
	at   time.Time
}

const ticketTTL = 30 * time.Second

// checkPath needs a logged-in user on PBS and PVE: it returns the permissions of the caller.
const checkPath = "/api2/json/access/permissions"

// renewPath renews a ticket (POST with username and the ticket as password).
const renewPath = "/api2/json/access/ticket"

func (a *Auth) cookieName() string {
	if a.Kind == "pve" {
		return "PVEAuthCookie"
	}
	return "PBSAuthCookie"
}

// ticketCookies are the cookies that may carry the ticket: newer Proxmox versions set it with the __Host- prefix, and an
// older cookie without the prefix can still be in the browser next to it.
func (a *Auth) ticketCookies(r *http.Request) []*http.Cookie {
	var out []*http.Cookie
	for _, name := range []string{"__Host-" + a.cookieName(), a.cookieName()} {
		for _, c := range r.Cookies() {
			if c.Name == name {
				out = append(out, c)
			}
		}
	}
	return out
}

// userOf reads the user id out of a ticket such as "PBS:root@pam:6575...::sig" (URL-encoded in the cookie).
func userOf(cookie string) string {
	v, err := url.PathUnescape(cookie)
	if err != nil {
		return ""
	}
	parts := strings.Split(v, ":")
	if len(parts) < 3 {
		return ""
	}
	return parts[1]
}

// check validates the ticket with the local API; the answer is kept for ticketTTL. The local API uses a self-signed
// certificate by default, so the certificate of this loopback call is not verified.
func (a *Auth) check(cookie string) (user string, ok bool) {
	user, ok, _ = a.verify(a.cookieName(), cookie)
	return user, ok
}

// verify is check with the reason why a ticket was refused, for the log and the error text.
func (a *Auth) verify(name, cookie string) (user string, ok bool, why string) {
	return a.verifyLog(name, cookie, true)
}

// verifyLog is verify; logIt says whether a refusal is written to the log (the self test refuses a made-up ticket on purpose).
func (a *Auth) verifyLog(name, cookie string, logIt bool) (user string, ok bool, why string) {
	a.once.Do(func() {
		a.client = &http.Client{Timeout: 5 * time.Second,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} // loopback only
		a.cache = map[string]cached{}
	})
	sum := sha256.Sum256([]byte(name + "=" + cookie))
	key := hex.EncodeToString(sum[:])
	a.mu.Lock()
	if c, hit := a.cache[key]; hit && time.Since(c.at) < ticketTTL {
		a.mu.Unlock()
		return c.user, c.ok, c.why
	}
	a.mu.Unlock()
	user = userOf(cookie)
	if user != "" {
		req, _ := http.NewRequest("GET", strings.TrimRight(a.API, "/")+checkPath, nil)
		req.AddCookie(&http.Cookie{Name: name, Value: cookie})
		resp, err := a.client.Do(req)
		switch {
		case err != nil:
			why = "cannot reach " + a.API + ": " + err.Error()
		case resp.StatusCode == http.StatusOK:
			resp.Body.Close()
			ok = true
		default:
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
			resp.Body.Close()
			why = fmt.Sprintf("%s answered %d %q", a.API+checkPath, resp.StatusCode, strings.TrimSpace(string(body)))
			// The cookie route was refused: ask the way the web interface itself does when it renews its ticket, with the
			// ticket as the password. PBS and PVE check the ticket then, whatever they think of the cookie.
			if renewed, why2 := a.renew(user, cookie); renewed {
				ok, why = true, ""
			} else if why2 != "" {
				why += "; renewal: " + why2
			}
		}
	} else {
		why = "the cookie has no user id"
	}
	if !ok && logIt && a.Logf != nil {
		dec, _ := url.PathUnescape(cookie)
		a.Logf("login check refused a ticket in %s (%d bytes, %d parts after decoding, starts with %q): %s", name, len(cookie), len(strings.Split(dec, ":")), prefix(dec, 4), why)
	}
	a.mu.Lock()
	if len(a.cache) > 256 {
		a.cache = map[string]cached{}
	}
	a.cache[key] = cached{user, ok, why, time.Now()}
	a.mu.Unlock()
	return user, ok, why
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func prefix(s string, n int) string {
	if len(s) < n {
		return s
	}
	return s[:n]
}

func (a *Auth) isAdmin(user string) bool {
	for _, u := range a.Admins {
		if u == user {
			return true
		}
	}
	return false
}

// middleware: every request needs a valid ticket; a POST needs an admin and an Origin that is this page's own.
func (a *Auth) middleware(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cands := a.ticketCookies(r)
		if len(cands) == 0 {
			deny(w, http.StatusUnauthorized, "not logged in: open this page from the Proxmox web interface")
			return
		}
		var user, why string
		var ok bool
		for _, c := range cands { // the first cookie Proxmox accepts wins
			if user, ok, why = a.verify(c.Name, c.Value); ok {
				break
			}
		}
		if !ok {
			deny(w, http.StatusUnauthorized, "the Proxmox login is not valid (any more): "+why)
			return
		}
		if r.Method == http.MethodPost {
			if !a.isAdmin(user) {
				deny(w, http.StatusForbidden, "only "+strings.Join(a.Admins, ", ")+" may change settings")
				return
			}
			if o := r.Header.Get("Origin"); o != "https://"+r.Host {
				deny(w, http.StatusForbidden, "request from a foreign origin")
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

func deny(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write([]byte(`{"error":` + quote(msg) + `}`))
}

func quote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}

// renew asks the ticket endpoint to renew the ticket: valid only if the ticket is genuine and belongs to user.
func (a *Auth) renew(user, cookie string) (bool, string) {
	ticket, err := url.PathUnescape(cookie)
	if err != nil {
		return false, "the ticket cannot be decoded"
	}
	resp, err := a.client.PostForm(strings.TrimRight(a.API, "/")+renewPath, url.Values{"username": {user}, "password": {ticket}})
	if err != nil {
		return false, err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Sprintf("%s answered %d %q", renewPath, resp.StatusCode, truncate(strings.TrimSpace(string(body)), 120))
	}
	var doc struct {
		Data struct {
			Username string `json:"username"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &doc) != nil || doc.Data.Username != user {
		return false, "the renewal answer does not name " + user
	}
	return true, ""
}

// SelfTest fails closed: the check endpoint must refuse a request without a ticket and one with a made-up ticket.
// If it answers 200 to either, the ticket check would let everyone in, and the service must not start with auth.
// ErrUnreachable means the local Proxmox API did not answer, as right after a boot before the Proxmox service is up.
var ErrUnreachable = errors.New("the Proxmox API is not reachable")

// WaitSelfTest runs SelfTest and, while the API cannot be reached, asks again every few seconds for up to the given time, because at
// boot this service can come up before the Proxmox one. Every other failure (a login that lets everyone in) ends it at once.
func (a *Auth) WaitSelfTest(total, every time.Duration, sleep func(time.Duration), logf func(string, ...any)) error {
	var err error
	for waited := time.Duration(0); ; waited += every {
		err = a.SelfTest()
		if err == nil || !errors.Is(err, ErrUnreachable) || waited >= total {
			return err
		}
		logf("login check: %v; waiting for the Proxmox service", err)
		sleep(every)
	}
}

func (a *Auth) SelfTest() error {
	// the made-up ticket must be refused; that is the expected answer, so it is not logged as a refusal
	if _, ok, _ := a.verifyLog(a.cookieName(), "PBS%3Anobody%40pam%3A00000000%3A%3Anot-a-ticket", false); ok {
		return fmt.Errorf("%s%s accepts a made-up ticket: not using it for the login", a.API, checkPath)
	}
	req, _ := http.NewRequest("GET", strings.TrimRight(a.API, "/")+checkPath, nil)
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach %s: %w (%v)", a.API, ErrUnreachable, err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return fmt.Errorf("%s%s answers 200 without a ticket: not using it for the login", a.API, checkPath)
	}
	return nil
}
