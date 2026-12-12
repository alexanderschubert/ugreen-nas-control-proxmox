package server

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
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
	Kind   string   // "pbs" or "pve"
	API    string   // https://127.0.0.1:8007 (PBS) or :8006 (PVE)
	Admins []string // user ids allowed to change settings

	once   sync.Once
	client *http.Client
	mu     sync.Mutex
	cache  map[string]cached
}

type cached struct {
	user string
	ok   bool
	at   time.Time
}

const ticketTTL = 30 * time.Second

// checkPath needs a logged-in user on PBS and PVE: it returns the permissions of the caller.
const checkPath = "/api2/json/access/permissions"

func (a *Auth) cookieName() string {
	if a.Kind == "pve" {
		return "PVEAuthCookie"
	}
	return "PBSAuthCookie"
}

// userOf reads the user id out of a ticket such as "PBS:root@pam:6575...::sig" (URL-encoded in the cookie).
func userOf(cookie string) string {
	v, err := url.QueryUnescape(cookie)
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
	a.once.Do(func() {
		a.client = &http.Client{Timeout: 5 * time.Second,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} // loopback only
		a.cache = map[string]cached{}
	})
	sum := sha256.Sum256([]byte(cookie))
	key := hex.EncodeToString(sum[:])
	a.mu.Lock()
	if c, hit := a.cache[key]; hit && time.Since(c.at) < ticketTTL {
		a.mu.Unlock()
		return c.user, c.ok
	}
	a.mu.Unlock()
	user = userOf(cookie)
	if user != "" {
		req, _ := http.NewRequest("GET", strings.TrimRight(a.API, "/")+checkPath, nil)
		req.AddCookie(&http.Cookie{Name: a.cookieName(), Value: cookie})
		if resp, err := a.client.Do(req); err == nil {
			resp.Body.Close()
			ok = resp.StatusCode == http.StatusOK
		}
	}
	a.mu.Lock()
	if len(a.cache) > 256 {
		a.cache = map[string]cached{}
	}
	a.cache[key] = cached{user, ok, time.Now()}
	a.mu.Unlock()
	return user, ok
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
		c, err := r.Cookie(a.cookieName())
		if err != nil {
			deny(w, http.StatusUnauthorized, "not logged in: open this page from the Proxmox web interface")
			return
		}
		user, ok := a.check(c.Value)
		if !ok {
			deny(w, http.StatusUnauthorized, "the Proxmox login is not valid (any more)")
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

// SelfTest fails closed: the check endpoint must refuse a request without a ticket and one with a made-up ticket.
// If it answers 200 to either, the ticket check would let everyone in, and the service must not start with auth.
func (a *Auth) SelfTest() error {
	if _, ok := a.check("PBS%3Anobody%40pam%3A00000000%3A%3Anot-a-ticket"); ok {
		return fmt.Errorf("%s%s accepts a made-up ticket: not using it for the login", a.API, checkPath)
	}
	req, _ := http.NewRequest("GET", strings.TrimRight(a.API, "/")+checkPath, nil)
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach %s: %w", a.API, err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return fmt.Errorf("%s%s answers 200 without a ticket: not using it for the login", a.API, checkPath)
	}
	return nil
}
