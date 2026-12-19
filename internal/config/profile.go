package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/curve"
)

// ProfileKind marks a file as a fan profile of this service. A profile carries the fan settings of one NAS (the mode, the curve, the
// limits, the deadband and the quiet hours) so that they can be kept, moved to another box or shared. It never carries the switch that turns
// the fan control on: importing a file cannot start the service writing to the fan chip.
const ProfileKind = "ugreen-nas-control-proxmox-fan-profile"

// Profile is the file.
type Profile struct {
	Schema   int           `json:"schema"`
	Kind     string        `json:"kind"`
	Mode     string        `json:"mode"`
	MinPct   float64       `json:"min_pct"`
	Points   []curve.Point `json:"points"`
	Limits   curve.Limits  `json:"limits"`
	Deadband int           `json:"deadband"`
	Quiet    curve.Quiet   `json:"quiet"`
}

// ProfileOf is the profile of the fan settings in c.
func ProfileOf(c Config) Profile {
	return Profile{Schema: 1, Kind: ProfileKind, Mode: c.Mode, MinPct: c.MinPct, Points: append([]curve.Point(nil), c.Points...), Limits: c.Limits, Deadband: c.Deadband, Quiet: c.Quiet}
}

// maxProfile is how much of a file is read.
const maxProfile = 32 << 10

// ParseProfile reads a profile and refuses anything that is not one: another schema, another kind, unknown keys, too much text.
func ParseProfile(r io.Reader) (Profile, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxProfile+1))
	if err != nil {
		return Profile{}, err
	}
	if len(b) > maxProfile {
		return Profile{}, errors.New("a fan profile is a few hundred bytes; this file is far too large")
	}
	var p Profile
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return Profile{}, fmt.Errorf("not a fan profile: %w", err)
	}
	if p.Kind != ProfileKind {
		return Profile{}, errors.New("not a fan profile of this service (kind)")
	}
	if p.Schema != 1 {
		return Profile{}, fmt.Errorf("fan profile schema %d: this version reads schema 1", p.Schema)
	}
	return p, nil
}

// Apply puts the profile into c (the fan settings only) and checks the result like a save would, so a profile that would not be accepted is
// refused here with the reason. The control switch and everything that is not a fan setting stay as they are.
func (p Profile) Apply(c Config) (Config, error) {
	c.Mode, c.MinPct, c.Points, c.Limits, c.Deadband, c.Quiet = p.Mode, p.MinPct, append([]curve.Point(nil), p.Points...), p.Limits, p.Deadband, p.Quiet
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}
