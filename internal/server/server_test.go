package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/config"
)

func newServer(t *testing.T) (*httptest.Server, *config.Store) {
	t.Helper()
	store, _ := config.Open("")
	static := fstest.MapFS{"index.html": {Data: []byte("<h1>ok</h1>")}}
	return httptest.NewServer(Handler(Demo{Start: time.Now()}, store, true, static)), store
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
	if !s.Demo || s.Model != "DXP4800 GT" || len(s.Disks) != 4 || s.Fan.TargetPct == nil || s.Fan.Applied {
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
	h := Handler(Demo{Start: time.Now()}, store, true, fstest.MapFS{"index.html": {Data: []byte("x")}}, "nas.lan")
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
