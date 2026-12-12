// Package regstate keeps the registers of a fan header as they were before this program took the header over, in a
// file on tmpfs, and puts them back. Used by the fan test and the controller, so a killed process can be undone with
// -fan-restore. The idea is the one of the Unraid plugin's BIOS snapshot and probe restore file (MIT).
package regstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Regs is the monitor of the chip.
type Regs interface {
	Read(reg byte) (byte, error)
	Write(reg, val byte) error
}

// Saved is the state of one header before it was written.
type Saved struct {
	Header  int  `json:"header"`
	CtrlReg byte `json:"ctrl_reg"`
	DutyReg byte `json:"duty_reg"`
	Ctrl    byte `json:"ctrl"`
	Duty    byte `json:"duty"`
}

// Write stores s atomically.
func Write(path string, s Saved) error {
	b, _ := json.Marshal(s)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Put writes the saved duty and control back and reads both to check.
func Put(r Regs, s Saved) error {
	if err := r.Write(s.DutyReg, s.Duty); err != nil {
		return err
	}
	if err := r.Write(s.CtrlReg, s.Ctrl); err != nil {
		return err
	}
	for _, c := range []struct{ reg, want byte }{{s.DutyReg, s.Duty}, {s.CtrlReg, s.Ctrl}} {
		if got, err := r.Read(c.reg); err != nil || got != c.want {
			return fmt.Errorf("register 0x%02x reads 0x%02x after restore, expected 0x%02x", c.reg, got, c.want)
		}
	}
	return nil
}

// Restore puts back what the file holds and removes it; ErrNothing when there is no file.
func Restore(r Regs, path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNothing
	}
	if err != nil {
		return err
	}
	var s Saved
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if err := Put(r, s); err != nil {
		return err
	}
	return os.Remove(path)
}

// ErrNothing says there was nothing to restore.
var ErrNothing = errors.New("nothing to restore")

// Exists reports whether a state file is there.
func Exists(path string) bool { _, err := os.Stat(path); return err == nil }
