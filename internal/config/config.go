// Package config holds the settings and their file.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/curve"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/led"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/notify"
)

// Modes: bios leaves the fans alone; quiet, standard, performance and full use fixed curves; custom uses Points.
var Modes = []string{"bios", "quiet", "standard", "performance", "full", "custom"}

// Config is what the web page edits. The prototype only decides speeds; it writes nothing to the fan chip.
type Config struct {
	Mode   string        `json:"mode"`
	MinPct float64       `json:"min_pct"`
	Points []curve.Point `json:"points"`
	Limits curve.Limits  `json:"limits"`
	// Control switches the fan controller on. Off means the chip's own automatic mode drives the fans.
	Control bool `json:"control"`
	LED     LED  `json:"led"`
	// Notify sends messages to Proxmox (a mail to root, which its notification system picks up).
	Notify notify.Settings `json:"notify"`
}

// LED is the setting of the front LEDs. Off means the page writes nothing and the LEDs keep their last state.
type LED struct {
	Enabled    bool                      `json:"enabled"`
	Mode       string                    `json:"mode"`       // status or manual
	Brightness int                       `json:"brightness"` // percent 1..100
	Manual     map[string]led.ManualLook `json:"manual"`
	Night      led.Night                 `json:"night"`
	Speed      led.SpeedColors           `json:"speed"`
	Shutdown   led.Shutdown              `json:"shutdown"`
	// States are the colours of the status mode for ZFS, SMART and the Proxmox tasks.
	States led.States `json:"states"`
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Validate checks the LED settings.
func (l LED) Validate() error {
	if l.Mode != "status" && l.Mode != "manual" {
		return fmt.Errorf("led mode %q: status or manual", l.Mode)
	}
	if l.Brightness < 1 || l.Brightness > 100 {
		return errors.New("led brightness must be 1..100")
	}
	for name, m := range l.Manual {
		if _, err := led.IDOf(name); err != nil {
			return err
		}
		if !hexColor.MatchString(m.Color) {
			return fmt.Errorf("led %s: colour must look like #rrggbb", name)
		}
		switch m.Effect {
		case "static", "breath", "blink", "off":
		default:
			return fmt.Errorf("led %s: effect %q", name, m.Effect)
		}
	}
	for k, c := range l.Speed.Colors {
		known := false
		for _, st := range led.SpeedSteps {
			known = known || k == fmt.Sprint(st)
		}
		if !known || !hexColor.MatchString(c) {
			return fmt.Errorf("led speed colour %q: step 10, 100, 1000, 2500, 5000 or 10000 and a colour like #rrggbb", k)
		}
	}
	if sd := l.Shutdown; (sd.Color != "" && !hexColor.MatchString(sd.Color)) || (sd.Effect != "" && sd.Effect != "blink" && sd.Effect != "breath") {
		return errors.New("shutdown signal: colour like #rrggbb, effect blink or breath")
	}
	n := l.Night
	if n.From < 0 || n.From > 23 || n.To < 0 || n.To > 23 || n.Brightness < 0 || n.Brightness > 100 {
		return errors.New("night mode: hours 0..23, brightness 0..100")
	}
	return nil
}

// LEDSettings is what the LED manager gets from the config.
func (c Config) LEDSettings() led.Settings {
	return led.Settings{Enabled: c.LED.Enabled, Mode: c.LED.Mode, Brightness: c.LED.Brightness, Manual: c.LED.Manual,
		Night: c.LED.Night, Speed: c.LED.Speed, Shutdown: c.LED.Shutdown, States: c.LED.States, WarmC: 45, HotC: c.Limits.Disk}
}

// Default is standard mode with the safety limits of the main project's UI.
func Default() Config {
	return Config{
		Notify: notify.Settings{Stall: true, Emergency: true},
		Mode:   "standard",
		MinPct: 20,
		Points: append([]curve.Point(nil), curve.Presets["standard"]...),
		Limits: curve.Limits{CPU: 90, Disk: 55},
		LED: LED{Mode: "status", Brightness: 80, Night: led.Night{From: 23, To: 7, Brightness: 10}, Shutdown: led.Shutdown{Color: "#ff8c00", Effect: "blink"}, States: led.States{ZFS: true, SMART: true, Jobs: true},
			Manual: map[string]led.ManualLook{
				"power": {Color: "#ffffff", Effect: "static"}, "netdev": {Color: "#2f7fd1", Effect: "static"},
				"disk1": {Color: "#2e9d4f", Effect: "static"}, "disk2": {Color: "#2e9d4f", Effect: "static"}}},
	}
}

// Validate rejects anything the decision code could not handle.
func (c Config) Validate() error {
	ok := false
	for _, m := range Modes {
		ok = ok || m == c.Mode
	}
	if !ok {
		return fmt.Errorf("unknown mode %q", c.Mode)
	}
	if c.MinPct < 0 || c.MinPct > 50 {
		return errors.New("min_pct must be 0..50")
	}
	if c.Limits.CPU < 70 || c.Limits.CPU > 100 || c.Limits.Disk < 40 || c.Limits.Disk > 65 {
		return errors.New("limits out of range (cpu 70..100, disk 40..65)")
	}
	if err := c.LED.Validate(); err != nil {
		return err
	}
	return curve.Validate(c.Points)
}

// Curve is the curve of the current mode; nil for bios.
func (c Config) Curve() []curve.Point {
	switch c.Mode {
	case "bios":
		return nil
	case "full":
		return []curve.Point{{Temp: 0, Pct: 100}, {Temp: 100, Pct: 100}}
	case "custom":
		return c.Points
	}
	return curve.Presets[c.Mode]
}

// Store keeps the config in memory and in a file; the file is written to a temporary name and renamed.
type Store struct {
	mu   sync.Mutex
	path string
	cfg  Config
}

// Open reads path; a missing file means the defaults. An invalid file is an error, never silently replaced.
func Open(path string) (*Store, error) {
	s := &Store{path: path, cfg: Default()}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) || path == "" {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := s.cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// Get returns a copy.
func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cfg
	c.Points = append([]curve.Point(nil), c.Points...)
	return c
}

// Set validates, stores and writes the file.
func (s *Store) Set(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path != "" {
		if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
			return err
		}
		b, _ := json.MarshalIndent(c, "", "  ")
		tmp := s.path + ".tmp"
		if err := os.WriteFile(tmp, b, 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmp, s.path); err != nil {
			return err
		}
	}
	s.cfg = c
	return nil
}
