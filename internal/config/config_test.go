package config

import (
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/led"
	"os"
	"path/filepath"
	"testing"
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
