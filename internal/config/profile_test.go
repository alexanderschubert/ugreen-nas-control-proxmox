package config

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/curve"
)

func TestProfileRoundTrip(t *testing.T) {
	c := Default()
	c.Mode, c.MinPct, c.Deadband = "custom", 30, 4
	c.Points = []curve.Point{{Temp: 35, Pct: 30}, {Temp: 55, Pct: 60}, {Temp: 75, Pct: 100}}
	c.Limits = curve.Limits{CPU: 85, Disk: 50}
	c.Quiet = curve.Quiet{Enabled: true, From: "22:00", To: "06:30", Days: []bool{true, true, true, true, true, false, false}, Pct: 45}
	c.Control = true // not part of a profile
	b, _ := json.Marshal(ProfileOf(c))
	p, err := ParseProfile(strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	other := Default()
	other.Control = false
	got, err := p.Apply(other)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode != "custom" || got.MinPct != 30 || got.Deadband != 4 || got.Limits.CPU != 85 || len(got.Points) != 3 || got.Quiet.Pct != 45 || got.Quiet.From != "22:00" {
		t.Errorf("the fan settings arrive: %+v", got)
	}
	if got.Control {
		t.Error("a profile never switches the fan control on")
	}
	if got.LED.Brightness != other.LED.Brightness || got.MQTT.Port != other.MQTT.Port {
		t.Error("everything that is not a fan setting stays")
	}
}

func TestProfileRefusals(t *testing.T) {
	good := ProfileOf(Default())
	enc := func(mut func(*Profile)) string {
		p := good
		mut(&p)
		b, _ := json.Marshal(p)
		return string(b)
	}
	for name, in := range map[string]string{
		"not json":        "nonsense",
		"another kind":    enc(func(p *Profile) { p.Kind = "something-else" }),
		"another schema":  enc(func(p *Profile) { p.Schema = 2 }),
		"unknown key":     strings.Replace(enc(func(p *Profile) {}), `"mode"`, `"control":true,"mode"`, 1),
		"far too large":   `{"kind":"` + strings.Repeat("x", 40000) + `"}`,
		"an empty object": `{}`,
	} {
		if _, err := ParseProfile(strings.NewReader(in)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	// A profile that parses but would not be saved is refused by Apply with the reason of the save.
	for name, mut := range map[string]func(*Profile){
		"an unknown mode":               func(p *Profile) { p.Mode = "turbo" },
		"a limit out of range":          func(p *Profile) { p.Limits.CPU = 50 },
		"a deadband too big":            func(p *Profile) { p.Deadband = 30 },
		"a bad quiet window":            func(p *Profile) { p.Quiet = curve.Quiet{Enabled: true, From: "late", To: "07:00", Pct: 40} },
		"temperatures that do not rise": func(p *Profile) { p.Points = []curve.Point{{Temp: 60, Pct: 50}, {Temp: 40, Pct: 80}} },
	} {
		p := good
		mut(&p)
		if _, err := p.Apply(Default()); err == nil {
			t.Errorf("%s was applied", name)
		}
	}
}
