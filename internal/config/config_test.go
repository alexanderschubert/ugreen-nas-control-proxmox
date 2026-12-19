package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/led"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/mqtt"
)

func TestStoreRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "config.json")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	c := s.Get()
	c.Mode = "quiet"
	if err := s.Set(c); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(p)
	if err != nil || s2.Get().Mode != "quiet" {
		t.Fatalf("reopen: %v %+v", err, s2)
	}
}

func TestRejectsInvalid(t *testing.T) {
	s, _ := Open("")
	c := s.Get()
	c.Mode = "turbo"
	if s.Set(c) == nil {
		t.Error("unknown mode must fail")
	}
	c = s.Get()
	c.Limits.CPU = 50
	if s.Set(c) == nil {
		t.Error("limit out of range must fail")
	}
	p := filepath.Join(t.TempDir(), "bad.json")
	os.WriteFile(p, []byte("{not json"), 0o644)
	if _, err := Open(p); err == nil {
		t.Error("broken file must be an error")
	}
}

func TestLEDValidation(t *testing.T) {
	s, _ := Open("")
	c := s.Get()
	if c.LED.Enabled || c.LED.Mode != "status" || c.LED.Brightness != 80 {
		t.Errorf("LED defaults: %+v", c.LED)
	}
	for name, mod := range map[string]func(*Config){
		"mode":       func(c *Config) { c.LED.Mode = "disco" },
		"brightness": func(c *Config) { c.LED.Brightness = 0 },
		"colour":     func(c *Config) { c.LED.Manual["power"] = ledLook("red", "static") },
		"effect":     func(c *Config) { c.LED.Manual["power"] = ledLook("#ffffff", "strobe") },
		"unknown":    func(c *Config) { c.LED.Manual["fan"] = ledLook("#ffffff", "static") },
		"night":      func(c *Config) { c.LED.Night.From = 24 },
	} {
		c := s.Get()
		mod(&c)
		if s.Set(c) == nil {
			t.Errorf("%s must be rejected", name)
		}
	}
}

func ledLook(c, e string) led.ManualLook { return led.ManualLook{Color: c, Effect: e} }

func TestSpeedColoursValidate(t *testing.T) {
	c := Default()
	c.LED.Speed = led.SpeedColors{Enabled: true, Colors: map[string]string{"2500": "#00ff00", "10000": "#0000ff"}}
	if err := c.Validate(); err != nil {
		t.Errorf("valid speed colours refused: %v", err)
	}
	for _, bad := range []map[string]string{{"3000": "#00ff00"}, {"1000": "green"}, {"": "#00ff00"}} {
		c.LED.Speed.Colors = bad
		if c.Validate() == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestMQTTPasswordNeverReachesThePage(t *testing.T) {
	c := Default()
	c.MQTT = MQTT{Enabled: true, Host: "mqtt.lan", Port: 1883, User: "nas", Pass: "geheim", Interval: 5}
	pub := c.Public()
	if pub.MQTT.Pass != "" || !pub.MQTT.PassSet {
		t.Errorf("the page gets no password, only that there is one: %+v", pub.MQTT)
	}
	if c.MQTT.Pass != "geheim" {
		t.Error("Public changed the original")
	}
	b, _ := json.Marshal(pub)
	if strings.Contains(string(b), "geheim") {
		t.Errorf("the password is in the JSON for the page: %s", b)
	}
	// A save from the page has no password: the stored one stays. A typed one replaces it.
	back := pub.KeepSecrets(c)
	if back.MQTT.Pass != "geheim" || back.MQTT.PassSet {
		t.Errorf("unchanged: %+v", back.MQTT)
	}
	pub.MQTT.Pass = "neu"
	if got := pub.KeepSecrets(c).MQTT.Pass; got != "neu" {
		t.Errorf("a new password replaces it: %q", got)
	}
}

func TestMQTTValidate(t *testing.T) {
	ok := MQTT{Host: "mqtt.lan", Port: 1883, Interval: 5, Enabled: true}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mut := range map[string]func(*MQTT){
		"port 0":          func(m *MQTT) { m.Port = 0 },
		"interval 1":      func(m *MQTT) { m.Interval = 1 },
		"name with space": func(m *MQTT) { m.Name = "a b" },
		"no host on":      func(m *MQTT) { m.Host = "" },
		"url as host":     func(m *MQTT) { m.Host = "tcp://x" },
		"long password":   func(m *MQTT) { m.Pass = strings.Repeat("x", 300) },
	} {
		m := ok
		mut(&m)
		if m.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	off := MQTT{Port: 1883, Interval: 5} // off needs no host
	if err := off.Validate(); err != nil {
		t.Errorf("a publisher that is off needs no broker: %v", err)
	}
}

func TestMQTTSettingsTakeTheHostNameWhenNoNameIsGiven(t *testing.T) {
	s := MQTT{Host: "h", Port: 1883, Interval: 5}.Settings()
	if !mqtt.NameRe.MatchString(s.Name) {
		t.Errorf("the name from the host name is a valid topic name: %q", s.Name)
	}
	if got := (MQTT{Host: "h", Port: 1883, Interval: 5, Name: "keller"}).Settings().Name; got != "keller" {
		t.Errorf("%q", got)
	}
}

func TestPowerOnValidate(t *testing.T) {
	for _, m := range []string{"", "on", "off", "last"} {
		c := Default()
		c.PowerOn = m
		if err := c.Validate(); err != nil {
			t.Errorf("%q: %v", m, err)
		}
	}
	c := Default()
	c.PowerOn = "sometimes"
	if c.Validate() == nil {
		t.Error("an unknown mode must be refused")
	}
	if Default().PowerOn != "" {
		t.Error("writing the board must be off by default")
	}
}

func TestExcludeDisksValidate(t *testing.T) {
	c := Default()
	c.ExcludeDisks = []string{"ZW6X9Y", "sdb"}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.ExcludeDisks = []string{""}
	if c.Validate() == nil {
		t.Error("an empty key must be refused")
	}
	c.ExcludeDisks = make([]string, 65)
	for i := range c.ExcludeDisks {
		c.ExcludeDisks[i] = "x"
	}
	if c.Validate() == nil {
		t.Error("too many keys must be refused")
	}
	if len(Default().ExcludeDisks) != 0 {
		t.Error("no drive is excluded by default")
	}
}

func TestNVMeOffsetValidate(t *testing.T) {
	if Default().NVMeOffset != 15 {
		t.Error("the default offset is 15, as in the Unraid plugin")
	}
	for _, v := range []int{0, 15, 30} {
		c := Default()
		c.NVMeOffset = v
		if err := c.Validate(); err != nil {
			t.Errorf("%d: %v", v, err)
		}
	}
	for _, v := range []int{-1, 31} {
		c := Default()
		c.NVMeOffset = v
		if c.Validate() == nil {
			t.Errorf("%d must be refused", v)
		}
	}
}
