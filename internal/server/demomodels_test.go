package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/config"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/led"
)

func TestDemoModelsCatalogue(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range DemoModels {
		if m.ID == "" || m.Name == "" || m.DMI == "" || seen[m.ID] {
			t.Errorf("model %+v: id, name and DMI name are needed and the id is unique", m.ID)
		}
		seen[m.ID] = true
		if m.Hardware.Model != m.DMI {
			t.Errorf("%s: hardware is for %q, not %q", m.ID, m.Hardware.Model, m.DMI)
		}
	}
	if _, ok := demoModel(DefaultDemoModel); !ok {
		t.Errorf("the default model %q is not in the catalogue", DefaultDemoModel)
	}
}

func demoServer(t *testing.T) (*httptest.Server, *DemoState) {
	t.Helper()
	state, err := NewDemoState("", "")
	if err != nil {
		t.Fatal(err)
	}
	store, _ := config.Open("")
	h := Handler(Demo{Start: time.Now(), State: state}, store, fstest.MapFS{"index.html": {Data: []byte("x")}}, Options{Demo: true, DemoState: state})
	return httptest.NewServer(h), state
}

func post(t *testing.T, url, body string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(url, "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

func TestDemoSwitchModelAndProduct(t *testing.T) {
	ts, _ := demoServer(t)
	defer ts.Close()
	if code, _ := post(t, ts.URL+"/api/demo/model", `{"model":"dxp8800-plus","platform":"pve"}`); code != 200 {
		t.Fatalf("switch answered %d", code)
	}
	resp, _ := http.Get(ts.URL + "/api/status")
	var s Status
	json.NewDecoder(resp.Body).Decode(&s)
	if s.Model != "DXP8800 Plus" || s.Platform != "pve" || s.Hardware == nil || len(s.Hardware.Bays) != 8 {
		t.Errorf("after the switch: model %q, platform %q, hardware %+v", s.Model, s.Platform, s.Hardware)
	}
	if s.Hardware.Bays == nil || s.Hardware.Net == nil || s.Hardware.NVMe == nil || s.Hardware.Memory == nil {
		t.Errorf("the lists of the hardware must not be null: %+v", s.Hardware)
	}
	resp, _ = http.Get(ts.URL + "/api/update")
	var u struct{ Flavor string }
	json.NewDecoder(resp.Body).Decode(&u)
	if u.Flavor != "" && u.Flavor != "pbs" && u.Flavor != "pve" {
		t.Errorf("flavor %q", u.Flavor)
	}
}

func TestDemoSwitchRefusesUnknown(t *testing.T) {
	ts, state := demoServer(t)
	defer ts.Close()
	for _, body := range []string{`{"model":"nope"}`, `{"platform":"vmware"}`, `{"model":"dxp2800","extra":1}`, `nonsense`} {
		if code, _ := post(t, ts.URL+"/api/demo/model", body); code != http.StatusBadRequest {
			t.Errorf("%s: answered %d, want 400", body, code)
		}
	}
	if m, p := state.Get(); m.ID != DefaultDemoModel || p != "pbs" {
		t.Errorf("a refused switch changed the state: %s %s", m.ID, p)
	}
}

func TestDemoEveryModelServes(t *testing.T) {
	state, err := NewDemoState("", "")
	if err != nil {
		t.Fatal(err)
	}
	d := Demo{Start: time.Now(), State: state}
	for _, m := range DemoModels {
		if err := state.Set(m.ID, "pve"); err != nil {
			t.Fatal(err)
		}
		hw := d.Hardware()
		if hw.Model != m.DMI || hw.Bays == nil {
			t.Errorf("%s: hardware %+v", m.ID, hw)
		}
		if len(d.Disks()) > len(hw.Bays) {
			t.Errorf("%s: more disks than bays", m.ID)
		}
		if (m.LED == "none") != (d.LED() == nil) {
			t.Errorf("%s: LED support %q but LED() is %v", m.ID, m.LED, d.LED())
		}
	}
}

func TestDemoLEDsFollowTheScenarioAndTheSettings(t *testing.T) {
	state, _ := NewDemoState("dxp4800-gt", "pbs")
	store, _ := config.Open("")
	d := Demo{Start: time.Now(), State: state, Store: store}
	look := func(name string) string { return d.LED().Looks[name] }

	if got := look("disk1"); got != "#2e9d4f static" {
		t.Errorf("a healthy bay: %q", got)
	}
	for scenario, want := range map[string][2]string{
		"scrub":     {"disk1", "#00c8c8 breath"},
		"resilver":  {"disk1", "#ff8c00 breath"},
		"fault":     {"disk2", "#d9352b blink"}, // the second drive of the pool
		"smartwarn": {"disk1", "#e0a000 breath"},
		"smartfail": {"disk1", "#d9352b blink"},
		"jobrun":    {"power", "#ffffff breath"},
		"jobfail":   {"power", "#d9352b blink"},
	} {
		if err := state.SetScenario(scenario); err != nil {
			t.Fatal(err)
		}
		if got := look(want[0]); got != want[1] {
			t.Errorf("%s: %s is %q, want %q", scenario, want[0], got, want[1])
		}
	}
	if err := state.SetScenario("nope"); err == nil {
		t.Error("an unknown scenario is refused")
	}

	// The colour chosen on the page shows, like on the real device.
	state.SetScenario("")
	c := store.Get()
	c.LED.Manual["power"] = led.ManualLook{Color: "#ff0000", Effect: "static"}
	if err := store.Set(c); err != nil {
		t.Fatal(err)
	}
	if got := look("power"); got != "#ff0000 static" {
		t.Errorf("the chosen power colour: %q", got)
	}
	// ... and a state can be switched off.
	state.SetScenario("smartfail")
	c.LED.States.SMART = false
	store.Set(c)
	if got := look("disk1"); got != "#2e9d4f static" {
		t.Errorf("smart switched off: %q", got)
	}
}

func TestDemoSwitchTakesAScenario(t *testing.T) {
	ts, state := demoServer(t)
	defer ts.Close()
	if code, _ := post(t, ts.URL+"/api/demo/model", `{"scenario":"scrub"}`); code != 200 || state.Scenario() != "scrub" {
		t.Errorf("answer %d, scenario %q", code, state.Scenario())
	}
	if code, _ := post(t, ts.URL+"/api/demo/model", `{"scenario":"nope"}`); code != http.StatusBadRequest || state.Scenario() != "scrub" {
		t.Errorf("an unknown scenario: answer %d, scenario %q", code, state.Scenario())
	}
}

func TestConfigPasswordStaysOnTheServer(t *testing.T) {
	store, _ := config.Open("")
	c := store.Get()
	c.MQTT = config.MQTT{Enabled: false, Host: "mqtt.lan", Port: 1883, User: "nas", Pass: "geheim", Interval: 5}
	if err := store.Set(c); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(Handler(Demo{Start: time.Now()}, store, fstest.MapFS{"index.html": {Data: []byte("x")}}, Options{Demo: true}))
	defer ts.Close()
	get := func(path string) string {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	for _, path := range []string{"/api/config", "/api/status"} {
		if body := get(path); strings.Contains(body, "geheim") || !strings.Contains(body, `"pass_set":true`) {
			t.Errorf("%s: the page must know that there is a password, not the password", path)
		}
	}
	// The page saves what it got: no password. The stored one stays.
	var got config.Config
	json.Unmarshal([]byte(get("/api/config")), &got)
	got.MQTT.Host = "other.lan"
	b, _ := json.Marshal(got)
	resp, err := http.Post(ts.URL+"/api/config", "application/json", bytes.NewReader(b))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("save: %v %v", err, resp)
	}
	if s := store.Get().MQTT; s.Host != "other.lan" || s.Pass != "geheim" {
		t.Errorf("host changed, password kept: %+v", s)
	}
	if code, m := post(t, ts.URL+"/api/mqtt/test", `{"host":"127.0.0.1","port":1,"interval":5,"name":"x"}`); code != http.StatusBadRequest || !strings.Contains(m["error"].(string), "Demo") {
		t.Errorf("the demo has no broker to test: %d %v", code, m)
	}
}

func TestFanProfileCheck(t *testing.T) {
	store, _ := config.Open("")
	ts := httptest.NewServer(Handler(Demo{Start: time.Now()}, store, fstest.MapFS{"index.html": {Data: []byte("x")}}, Options{Demo: true}))
	defer ts.Close()
	before := store.Get()
	good := config.ProfileOf(before)
	good.Mode, good.Deadband = "quiet", 3
	b, _ := json.Marshal(good)
	if code, _ := post(t, ts.URL+"/api/fan-profile/check", string(b)); code != 200 {
		t.Errorf("a good profile: %d", code)
	}
	if after := store.Get(); after.Mode != before.Mode || after.Deadband != before.Deadband {
		t.Error("a check stores nothing")
	}
	bad := good
	bad.Limits.CPU = 10
	b, _ = json.Marshal(bad)
	if code, m := post(t, ts.URL+"/api/fan-profile/check", string(b)); code != http.StatusBadRequest || !strings.Contains(m["error"].(string), "limits") {
		t.Errorf("a limit out of range: %d %v", code, m)
	}
	for _, in := range []string{"nonsense", `{"kind":"x"}`, `{"schema":1,"kind":"ugreen-nas-control-proxmox-fan-profile","mode":"standard","control":true}`} {
		if code, _ := post(t, ts.URL+"/api/fan-profile/check", in); code != http.StatusBadRequest {
			t.Errorf("%q: %d", in, code)
		}
	}
}
