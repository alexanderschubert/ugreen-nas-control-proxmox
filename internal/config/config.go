// Package config holds the settings and their file.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/curve"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/led"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/mqtt"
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
	// Deadband (percent, 0 is off) keeps the fan from following small changes of the target.
	Deadband int `json:"deadband"`
	// ExcludeDisks are drives (Disk.Key) that count neither for the fans nor for the emergency limit, for example an
	// external SSD that runs warm by itself.
	ExcludeDisks []string `json:"exclude_disks"`
	// NVMeOffset (degrees, 0..30) is subtracted from an NVMe SSD's temperature before it counts for the fans and the disk
	// limit: an SSD runs warmer than a hard disk.
	NVMeOffset int `json:"nvme_offset"`
	// Quiet caps the speed in a window of the day.
	Quiet curve.Quiet `json:"quiet"`
	// PowerOn is what the box does after a power loss: "" leaves the board alone, otherwise on, off or last. The BIOS
	// resets the board at every start, so the service writes it again when it differs.
	PowerOn string `json:"power_on"`
	LED     LED    `json:"led"`
	// Notify sends messages to Proxmox (a mail to root, which its notification system picks up).
	Notify notify.Settings `json:"notify"`
	// MQTT publishes the state to a broker, for displays and Home Assistant.
	MQTT MQTT `json:"mqtt"`
}

// MQTT is the setting of the publisher. The password lives only in the file: the page never gets it back (Public), and a save without a
// password keeps the one that is stored.
type MQTT struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	TLS      bool   `json:"tls"`
	User     string `json:"user"`
	Pass     string `json:"pass,omitempty"`
	PassSet  bool   `json:"pass_set,omitempty"` // set by Public for the page; ignored when it comes back
	Name     string `json:"name"`               // in the topics; empty takes the host name
	Interval int    `json:"interval"`           // seconds between two states
}

var mqttName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// Validate checks the MQTT settings. A host is only needed while the publisher is on.
func (m MQTT) Validate() error {
	if m.Port < 1 || m.Port > 65535 {
		return errors.New("mqtt: port 1..65535")
	}
	if m.Interval < 2 || m.Interval > 60 {
		return errors.New("mqtt: interval 2..60 seconds")
	}
	if m.Name != "" && !mqttName.MatchString(m.Name) {
		return errors.New("mqtt: the name has letters, digits, _ and -, at most 40")
	}
	if m.Enabled && (m.Host == "" || len(m.Host) > 253 || strings.ContainsAny(m.Host, " /\\@\"'")) {
		return errors.New("mqtt: the broker is a host name or an IP address")
	}
	for _, v := range []string{m.User, m.Pass} {
		if len(v) > 255 || strings.ContainsRune(v, 0) {
			return errors.New("mqtt: user name and password at most 255 characters, no NUL")
		}
	}
	return nil
}

// Settings are the connection settings of the publisher; an empty name becomes the host name of this machine (up to the first dot).
func (m MQTT) Settings() mqtt.Settings {
	name := m.Name
	if name == "" {
		name, _ = os.Hostname()
		if i := strings.IndexByte(name, '.'); i >= 0 {
			name = name[:i]
		}
		name = mqttNameChars.ReplaceAllString(name, "-")
		if name == "" {
			name = "nas"
		}
	}
	return mqtt.Settings{Host: m.Host, Port: m.Port, TLS: m.TLS, User: m.User, Pass: m.Pass, Name: name, Interval: m.Interval}
}

var mqttNameChars = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// Public is the config for the page: without the MQTT password, with a flag that says there is one.
func (c Config) Public() Config {
	c.MQTT.PassSet = c.MQTT.Pass != ""
	c.MQTT.Pass = ""
	return c
}

// KeepSecrets takes the secrets that the page does not send from the stored config: an empty MQTT password means "unchanged".
func (c Config) KeepSecrets(stored Config) Config {
	if c.MQTT.Pass == "" {
		c.MQTT.Pass = stored.MQTT.Pass
	}
	c.MQTT.PassSet = false
	return c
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
		Notify:     notify.Settings{Stall: true, Emergency: true},
		NVMeOffset: 15,
		MQTT:       MQTT{Port: 1883, Interval: 5},
		Mode:       "standard",
		MinPct:     20,
		Quiet:      curve.Quiet{From: "23:00", To: "07:00", Pct: 40},
		Points:     append([]curve.Point(nil), curve.Presets["standard"]...),
		Limits:     curve.Limits{CPU: 90, Disk: 55},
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
	if err := c.MQTT.Validate(); err != nil {
		return err
	}
	if c.Deadband < 0 || c.Deadband > 10 {
		return errors.New("deadband must be 0..10")
	}
	if err := c.Quiet.Validate(); err != nil {
		return err
	}
	if c.NVMeOffset < 0 || c.NVMeOffset > 30 {
		return errors.New("nvme_offset must be 0..30")
	}
	if len(c.ExcludeDisks) > 64 {
		return errors.New("exclude_disks: at most 64 drives")
	}
	for _, k := range c.ExcludeDisks {
		if k == "" || len(k) > 128 {
			return errors.New("exclude_disks: a drive key must be 1..128 characters")
		}
	}
	switch c.PowerOn {
	case "", "on", "off", "last":
	default:
		return errors.New("power_on must be empty, on, off or last")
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
		if err := os.WriteFile(tmp, b, 0o600); err != nil { // the file can hold the password of the MQTT broker
			return err
		}
		if err := os.Rename(tmp, s.path); err != nil {
			return err
		}
	}
	s.cfg = c
	return nil
}
