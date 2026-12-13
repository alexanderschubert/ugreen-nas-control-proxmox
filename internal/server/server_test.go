package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/config"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/history"
)

func newServer(t *testing.T) (*httptest.Server, *config.Store) {
	t.Helper()
	store, _ := config.Open("")
	static := fstest.MapFS{"index.html": {Data: []byte("<h1>ok</h1>")}}
	return httptest.NewServer(Handler(Demo{Start: time.Now()}, store, static, Options{Demo: true})), store
}

func TestStatus(t *testing.T) {
	ts, _ := newServer(t)
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	var s Status
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		t.Fatal(err)
	}
	if !s.Demo || s.Model != "DXP2800" || len(s.Disks) != 4 || s.Fan.TargetPct == nil || s.Fan.Applied {
		t.Errorf("unexpected status %+v", s)
	}
}

func TestConfigPost(t *testing.T) {
	ts, store := newServer(t)
	defer ts.Close()
	c := store.Get()
	c.Mode = "performance"
	b, _ := json.Marshal(c)
	resp, _ := http.Post(ts.URL+"/api/config", "application/json", strings.NewReader(string(b)))
	if resp.StatusCode != 200 || store.Get().Mode != "performance" {
		t.Errorf("post: %d %+v", resp.StatusCode, store.Get())
	}
	resp, _ = http.Post(ts.URL+"/api/config", "application/json", strings.NewReader(`{"mode":"turbo"}`))
	if resp.StatusCode != 400 {
		t.Errorf("bad mode gave %d", resp.StatusCode)
	}
	resp, _ = http.Post(ts.URL+"/api/config", "application/json", strings.NewReader(`{"mode":"quiet","surprise":1}`))
	if resp.StatusCode != 400 {
		t.Errorf("unknown field gave %d", resp.StatusCode)
	}
}

func TestStatic(t *testing.T) {
	ts, _ := newServer(t)
	defer ts.Close()
	resp, _ := http.Get(ts.URL + "/")
	if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("static: %d %v", resp.StatusCode, resp.Header)
	}
}

func TestGuard(t *testing.T) {
	ts, _ := newServer(t)
	defer ts.Close()
	req, _ := http.NewRequest("GET", ts.URL+"/api/status", nil)
	req.Host = "evil.example"
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 403 {
		t.Errorf("foreign Host gave %d", resp.StatusCode)
	}
	resp, _ := http.Post(ts.URL+"/api/config", "text/plain", strings.NewReader(`{"mode":"quiet"}`))
	if resp.StatusCode != 415 {
		t.Errorf("text/plain POST gave %d", resp.StatusCode)
	}
	store, _ := config.Open("")
	h := Handler(Demo{Start: time.Now()}, store, fstest.MapFS{"index.html": {Data: []byte("x")}}, Options{Demo: true, AllowedHosts: []string{"nas.lan"}})
	srv := httptest.NewServer(h)
	defer srv.Close()
	req, _ = http.NewRequest("GET", srv.URL+"/api/status", nil)
	req.Host = "nas.lan:8444"
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 200 {
		t.Errorf("allowed host gave %d", resp.StatusCode)
	}
}

func TestControlSwitch(t *testing.T) {
	ts, store := newServer(t)
	defer ts.Close()
	c := store.Get()
	c.Control = true
	b, _ := json.Marshal(c)
	resp, _ := http.Post(ts.URL+"/api/config", "application/json", strings.NewReader(string(b)))
	if resp.StatusCode != 200 || !store.Get().Control {
		t.Errorf("demo has fan control: %d", resp.StatusCode)
	}
}

func fakeProxmox(t *testing.T, valid string) *httptest.Server {
	t.Helper()
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("PBSAuthCookie")
		if r.URL.Path != checkPath || err != nil || c.Value != valid {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"data":{"version":"4"}}`))
	}))
}

func authedServer(t *testing.T, ticket string) (*httptest.Server, *config.Store) {
	t.Helper()
	pbs := fakeProxmox(t, ticket)
	t.Cleanup(pbs.Close)
	store, _ := config.Open("")
	a := &Auth{Kind: "pbs", API: pbs.URL, Admins: []string{"root@pam"}}
	h := Handler(Demo{Start: time.Now()}, store, fstest.MapFS{"index.html": {Data: []byte("x")}}, Options{Demo: true, Auth: a})
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	return srv, store
}

func doReq(t *testing.T, srv *httptest.Server, method, path, cookie, origin, body string) int {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "PBSAuthCookie", Value: cookie})
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode
}

func TestAuthTicket(t *testing.T) {
	good := "PBS%3Aroot%40pam%3A6575AB%3A%3Asig"
	srv, store := authedServer(t, good)
	if c := doReq(t, srv, "GET", "/api/status", "", "", ""); c != 401 {
		t.Errorf("no cookie gave %d", c)
	}
	if c := doReq(t, srv, "GET", "/api/status", "PBS%3Aroot%40pam%3A00%3A%3Aforged", "", ""); c != 401 {
		t.Errorf("a ticket the API rejects gave %d", c)
	}
	if c := doReq(t, srv, "GET", "/api/status", good, "", ""); c != 200 {
		t.Errorf("valid ticket gave %d", c)
	}
	c := store.Get()
	c.Mode = "quiet"
	b, _ := json.Marshal(c)
	own := srv.URL
	if code := doReq(t, srv, "POST", "/api/config", good, "https://evil.example", string(b)); code != 403 {
		t.Errorf("foreign origin gave %d", code)
	}
	if code := doReq(t, srv, "POST", "/api/config", good, own, string(b)); code != 200 || store.Get().Mode != "quiet" {
		t.Errorf("admin from own origin gave %d", code)
	}
}

func TestAuthOnlyAdminsWrite(t *testing.T) {
	user := "PBS%3Aalice%40pbs%3A6575AB%3A%3Asig"
	srv, _ := authedServer(t, user)
	if c := doReq(t, srv, "GET", "/api/status", user, "", ""); c != 200 {
		t.Errorf("a valid non-admin may read: %d", c)
	}
	if c := doReq(t, srv, "POST", "/api/config", user, srv.URL, "{}"); c != 403 {
		t.Errorf("a non-admin must not write: %d", c)
	}
}

func TestUserOf(t *testing.T) {
	if userOf("PBS%3Aroot%40pam%3A6575AB%3A%3Asig") != "root@pam" || userOf("garbage") != "" {
		t.Error("user from ticket")
	}
}

func TestSelfTest(t *testing.T) {
	pbs := fakeProxmox(t, "PBS%3Aroot%40pam%3A6575AB%3A%3Asig")
	defer pbs.Close()
	logged := 0
	a := &Auth{Kind: "pbs", API: pbs.URL, Logf: func(string, ...any) { logged++ }}
	if err := a.SelfTest(); err != nil {
		t.Errorf("a proper API must pass: %v", err)
	}
	if logged != 0 {
		t.Errorf("the made-up ticket of the self test is refused on purpose and not logged: %d lines", logged)
	}
	open := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("{}")) }))
	defer open.Close()
	if err := (&Auth{Kind: "pbs", API: open.URL}).SelfTest(); err == nil {
		t.Error("an endpoint that answers 200 to everyone must fail the self test")
	}
	if err := (&Auth{Kind: "pbs", API: "https://127.0.0.1:1"}).SelfTest(); err == nil {
		t.Error("an unreachable API must fail")
	}
}

func TestRefusalExplainsItself(t *testing.T) {
	pbs := fakeProxmox(t, "PBS%3Aroot%40pam%3A6575AB%3A%3Asig")
	defer pbs.Close()
	var logged string
	a := &Auth{Kind: "pbs", API: pbs.URL, Logf: func(f string, args ...any) { logged = fmt.Sprintf(f, args...) }}
	if _, ok, why := a.verify("PBSAuthCookie", "PBS%3Aroot%40pam%3A00%3A%3Aforged"); ok || !strings.Contains(why, "401") {
		t.Errorf("why %q", why)
	}
	if !strings.Contains(logged, "refused a ticket") || strings.Contains(logged, "forged") {
		t.Errorf("the log explains the refusal and never holds the ticket: %q", logged)
	}
}

// renewalOnly is a Proxmox that rejects the cookie route but renews a genuine ticket, as a PBS might that reads cookies differently.
func renewalOnly(t *testing.T, genuine string) *httptest.Server {
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == renewPath && r.Method == http.MethodPost {
			r.ParseForm()
			ticket := r.PostForm.Get("password")
			if ticket == genuine && r.PostForm.Get("username") == "root@pam" {
				w.Write([]byte(`{"data":{"username":"root@pam","ticket":"new"}}`))
				return
			}
		}
		w.WriteHeader(401)
		w.Write([]byte(`{"message":"authentication failed"}`))
	}))
}

func TestRenewalFallback(t *testing.T) {
	genuine := "PBS:root@pam:6575AB::sig"
	pbs := renewalOnly(t, genuine)
	defer pbs.Close()
	a := &Auth{Kind: "pbs", API: pbs.URL}
	cookie := "PBS%3Aroot%40pam%3A6575AB%3A%3Asig"
	if user, ok, why := a.verify("PBSAuthCookie", cookie); !ok || user != "root@pam" {
		t.Errorf("a genuine ticket must pass through the renewal: %v %q", ok, why)
	}
	if _, ok, why := a.verify("PBSAuthCookie", "PBS%3Aroot%40pam%3A6575AB%3A%3Aforged"); ok || !strings.Contains(why, "renewal") {
		t.Errorf("a forged ticket must fail and say why: %v %q", ok, why)
	}
	if _, ok, _ := a.verify("PBSAuthCookie", "PBS%3Aalice%40pbs%3A6575AB%3A%3Asig"); ok {
		t.Error("the user in the cookie must match the ticket's user")
	}
	if err := a.SelfTest(); err != nil {
		t.Errorf("self test: %v", err)
	}
}

// hostCookieProxmox accepts a ticket only in the __Host-PBSAuthCookie cookie, as a newer PBS might.
func hostCookieProxmox(t *testing.T, valid string) *httptest.Server {
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("__Host-PBSAuthCookie")
		if r.URL.Path == checkPath && err == nil && c.Value == valid {
			w.Write([]byte(`{"data":{}}`))
			return
		}
		w.WriteHeader(401)
		w.Write([]byte(`{"message":"authentication failed"}`))
	}))
}

func TestHostPrefixedCookieAndStaleOne(t *testing.T) {
	good := "PBS%3Aroot%40pam%3A6575AB%3A%3Asig"
	pbs := hostCookieProxmox(t, good)
	defer pbs.Close()
	store, _ := config.Open("")
	a := &Auth{Kind: "pbs", API: pbs.URL, Admins: []string{"root@pam"}}
	srv := httptest.NewTLSServer(Handler(Demo{Start: time.Now()}, store, fstest.MapFS{"index.html": {Data: []byte("x")}}, Options{Demo: true, Auth: a}))
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/api/status", nil)
	req.AddCookie(&http.Cookie{Name: "PBSAuthCookie", Value: "PBS%3Aroot%40pam%3A0001%3A%3Astale"}) // an old cookie from before
	req.AddCookie(&http.Cookie{Name: "__Host-PBSAuthCookie", Value: good})
	resp, err := srv.Client().Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Errorf("the prefixed cookie must win over a stale one: %v %v", err, resp)
	}
	req2, _ := http.NewRequest("GET", srv.URL+"/api/status", nil)
	req2.AddCookie(&http.Cookie{Name: "PBSAuthCookie", Value: "PBS%3Aroot%40pam%3A0001%3A%3Astale"})
	if resp, _ := srv.Client().Do(req2); resp.StatusCode != 401 {
		t.Errorf("only a stale cookie must be refused: %d", resp.StatusCode)
	}
}

// The web interface writes the cookie with escape(): a + in the signature stays a +, and it must stay one when the ticket is
// sent on (a query-string decoding would turn it into a space and break the signature).
func TestPlusInTicketSurvives(t *testing.T) {
	genuine := "PBS:root@pam:6575AB::ab+cd/ef=="
	pbs := renewalOnly(t, genuine)
	defer pbs.Close()
	a := &Auth{Kind: "pbs", API: pbs.URL}
	if _, ok, why := a.verify("PBSAuthCookie", "PBS%3Aroot@pam%3A6575AB%3A%3Aab+cd/ef%3D%3D"); !ok {
		t.Errorf("a + in the signature must survive the renewal: %q", why)
	}
}

func TestIdentifyRoute(t *testing.T) {
	ts, _ := newServer(t)
	defer ts.Close()
	post := func(body string) int {
		resp, err := http.Post(ts.URL+"/api/led/identify", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode
	}
	if c := post(`{"led":"disk1","on":true}`); c != 200 {
		t.Errorf("identify gave %d", c)
	}
	resp, _ := http.Get(ts.URL + "/api/status")
	var s Status
	json.NewDecoder(resp.Body).Decode(&s)
	if s.LEDState == nil || s.LEDState.Identify["disk1"] == 0 {
		t.Errorf("status shows no running identify: %+v", s.LEDState)
	}
	if c := post(`{"led":"disk1","on":false}`); c != 200 {
		t.Errorf("stop gave %d", c)
	}
	for _, bad := range []string{`{"led":"power","on":true}`, `{"led":"disk1","on":true,"x":1}`, `nonsense`} {
		if c := post(bad); c != 400 {
			t.Errorf("%s gave %d", bad, c)
		}
	}
}

func TestHistoryRoute(t *testing.T) {
	rec := history.New(Capacity)
	DemoHistory(rec, time.Now())
	store, _ := config.Open("")
	static := fstest.MapFS{"index.html": {Data: []byte("x")}}
	ts := httptest.NewServer(Handler(Demo{Start: time.Now()}, store, static, Options{Demo: true, History: rec}))
	defer ts.Close()
	get := func(q string) history.Result {
		resp, err := http.Get(ts.URL + "/api/history" + q)
		if err != nil {
			t.Fatal(err)
		}
		var r history.Result
		json.NewDecoder(resp.Body).Decode(&r)
		return r
	}
	h1, h24 := get("?range=1h"), get("?range=24h")
	if len(h1.Samples) == 0 || len(h1.Samples) > 360 || len(h24.Samples) == 0 || len(h24.Samples) > 1440 {
		t.Errorf("the hour gives up to 360 points, the day up to 1440: %d %d", len(h1.Samples), len(h24.Samples))
	}
	if h24.Samples[0].T >= h1.Samples[0].T {
		t.Errorf("24 hours reach further back than one hour")
	}
	if h24.Since == 0 {
		t.Error("the recording start is reported")
	}
	// without a recorder the route answers with an empty list, not an error
	ts2, _ := newServer(t)
	defer ts2.Close()
	resp, _ := http.Get(ts2.URL + "/api/history")
	var r history.Result
	json.NewDecoder(resp.Body).Decode(&r)
	if resp.StatusCode != 200 || r.Samples == nil || len(r.Samples) != 0 {
		t.Errorf("no recorder: %d %+v", resp.StatusCode, r)
	}
}

func TestSampleFollowsTheDecision(t *testing.T) {
	s := Sample(Demo{Start: time.Now()}, config.Default(), time.Now())
	if s.CPU == nil || s.Disk == nil || s.Target == nil || s.Driver == "" {
		t.Errorf("a sample of the demo has temperatures, a target and a driver: %+v", s)
	}
}

func TestSampleInBiosMode(t *testing.T) {
	c := config.Default()
	c.Mode = "bios"
	if s := Sample(Demo{Start: time.Now()}, c, time.Now()); s.Driver != "bios" {
		t.Errorf("in BIOS mode the BIOS drives the fan: %q", s.Driver)
	}
}

func TestUpdateRoutes(t *testing.T) {
	ts, _ := newServer(t)
	defer ts.Close()
	// no updater: the state says so and a switch is refused
	resp, _ := http.Get(ts.URL + "/api/update")
	var st map[string]any
	json.NewDecoder(resp.Body).Decode(&st)
	if resp.StatusCode != 200 || st["enabled"] == true {
		t.Errorf("without an updater: %d %v", resp.StatusCode, st)
	}
	resp, _ = http.Post(ts.URL+"/api/update", "application/json", strings.NewReader(`{"action":"switch","channel":"next"}`))
	if resp.StatusCode != 400 {
		t.Errorf("no updater, no switch: %d", resp.StatusCode)
	}

	store, _ := config.Open("")
	static := fstest.MapFS{"index.html": {Data: []byte("x")}}
	ts2 := httptest.NewServer(Handler(Demo{Start: time.Now()}, store, static, Options{Demo: true, Updater: NewDemoUpdater()}))
	defer ts2.Close()
	post := func(body string) (int, map[string]any) {
		resp, err := http.Post(ts2.URL+"/api/update", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		json.NewDecoder(resp.Body).Decode(&m)
		return resp.StatusCode, m
	}
	if c, m := post(`{"action":"check"}`); c != 200 || m["version"] != "1.0.0" || m["channel"] != "stable" || m["update_available"] != true {
		t.Errorf("check: %d %v", c, m)
	}
	for _, bad := range []string{`{"action":"switch","channel":"beta"}`, `{"action":"install"}`, `{"action":"switch","channel":"next","x":1}`, `nonsense`} {
		if c, _ := post(bad); c != 400 {
			t.Errorf("%s gave %d", bad, c)
		}
	}
	if c, m := post(`{"action":"switch","channel":"next"}`); c != 200 || m["busy"] != "downloading" {
		t.Errorf("switch: %d %v", c, m)
	}
	if c, _ := post(`{"action":"switch","channel":"stable"}`); c != 400 {
		t.Errorf("a second switch while one runs: %d", c)
	}
}

func TestSelfTestWaitsForTheProxmoxService(t *testing.T) {
	pbs := fakeProxmox(t, "PBS%3Aroot%40pam%3A6575AB%3A%3Asig")
	defer pbs.Close()
	// the API answers from the third try on, as a Proxmox service that is still starting
	a := &Auth{Kind: "pbs", API: "https://127.0.0.1:1"}
	tries := 0
	sleep := func(time.Duration) {
		tries++
		if tries == 2 {
			a.API = pbs.URL
		}
	}
	logs := 0
	if err := a.WaitSelfTest(time.Minute, time.Second, sleep, func(string, ...any) { logs++ }); err != nil || tries != 2 || logs != 2 {
		t.Errorf("waited until the API answered: err=%v tries=%d logs=%d", err, tries, logs)
	}
	// it gives up when the time is over
	gone := &Auth{Kind: "pbs", API: "https://127.0.0.1:1"}
	slept := 0
	if err := gone.WaitSelfTest(5*time.Second, time.Second, func(time.Duration) { slept++ }, func(string, ...any) {}); err == nil || slept != 5 {
		t.Errorf("gives up after the total: err=%v slept=%d", err, slept)
	}
	// a login that lets everyone in is not waited for
	open := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("{}")) }))
	defer open.Close()
	slept = 0
	if err := (&Auth{Kind: "pbs", API: open.URL}).WaitSelfTest(time.Minute, time.Second, func(time.Duration) { slept++ }, func(string, ...any) {}); err == nil || slept != 0 {
		t.Errorf("an insecure answer fails at once: err=%v slept=%d", err, slept)
	}
}
