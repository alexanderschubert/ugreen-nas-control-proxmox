// Package config holds the settings and their file.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/curve"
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
}

// Default is standard mode with the safety limits of the main project's UI.
func Default() Config {
	return Config{
		Mode:   "standard",
		MinPct: 20,
		Points: append([]curve.Point(nil), curve.Presets["standard"]...),
		Limits: curve.Limits{CPU: 90, Disk: 55},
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
