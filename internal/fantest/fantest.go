// Package fantest is the one-shot fan test: set one header to a fixed speed for a few seconds, watch the tach, and put
// the registers back. The safety rules follow the fan probe of the Unraid plugin (probe.go, MIT): an explicit command
// only, nothing below the floor, the state before the first write kept in memory and in a restore file, written back on
// every exit (done, error, interrupt), a CPU ceiling checked every second, and a stalled fan aborts.
package fantest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/sensors"
)

// Regs is the monitor of the chip.
type Regs interface {
	Read(reg byte) (byte, error)
	Write(reg, val byte) error
}

// Options of one test.
type Options struct {
	Header    int
	Pct       int
	Seconds   int
	FloorPct  int             // nothing is written below this
	CPULimit  float64         // abort at or above this temperature
	CPUTemp   func() *float64 // nil result means unreadable, which aborts
	RestoreTo string          // restore file
	Log       func(string)
	Tick      time.Duration // 1 s in real use
}

type saved struct {
	Header  int  `json:"header"`
	CtrlReg byte `json:"ctrl_reg"`
	DutyReg byte `json:"duty_reg"`
	Ctrl    byte `json:"ctrl"`
	Duty    byte `json:"duty"`
}

func pctToDuty(p int) byte { return byte((p*255 + 50) / 100) }

// Run performs the test. The original register values are written back on every exit; an error names what went wrong.
func Run(ctx context.Context, r Regs, o Options) (err error) {
	h, ok := sensors.HeaderByNumber(o.Header)
	if !ok || !h.HasPWM || !h.Confirmed {
		return fmt.Errorf("header %d: only confirmed headers with a PWM output (2, 3, 4) can be tested", o.Header)
	}
	if o.FloorPct < 1 || o.Pct < o.FloorPct || o.Pct > 100 {
		return fmt.Errorf("speed must be %d..100 %%", o.FloorPct)
	}
	if o.Seconds < 5 || o.Seconds > 120 {
		return errors.New("duration must be 5..120 seconds")
	}
	if o.Tick <= 0 {
		o.Tick = time.Second
	}
	log := o.Log
	if log == nil {
		log = func(string) {}
	}
	if _, serr := os.Stat(o.RestoreTo); serr == nil {
		return fmt.Errorf("a restore file exists (%s): run -fan-restore first", o.RestoreTo)
	}
	ctrl, err := r.Read(h.Ctrl)
	if err != nil {
		return err
	}
	duty, err := r.Read(h.Duty)
	if err != nil {
		return err
	}
	rpmOf := func() int {
		lo, e1 := r.Read(h.TachLo)
		hi, e2 := r.Read(h.TachHi)
		if e1 != nil || e2 != nil {
			return -1
		}
		return sensors.RPMFromCount(int(hi)<<8 | int(lo))
	}
	before := rpmOf()
	log(fmt.Sprintf("header %d before: %d rpm, duty %d %%, %s", h.N, before, int(duty)*100/255, mode(ctrl)))
	if before == 0 {
		return errors.New("the fan does not turn before the test (0 rpm): not writing to a header without a fan")
	}
	s := saved{Header: h.N, CtrlReg: h.Ctrl, DutyReg: h.Duty, Ctrl: ctrl, Duty: duty}
	if err := writeSaved(o.RestoreTo, s); err != nil {
		return fmt.Errorf("cannot keep the restore file, nothing was written: %w", err)
	}
	// From here on every exit puts the registers back.
	defer func() {
		if rerr := restore(r, s); rerr != nil {
			err = errors.Join(err, rerr)
			log("RESTORE FAILED: " + rerr.Error() + " (file kept: " + o.RestoreTo + ")")
			return
		}
		os.Remove(o.RestoreTo)
		log(fmt.Sprintf("restored: control 0x%02x, duty 0x%02x", s.Ctrl, s.Duty))
	}()
	if ctrl&sensors.AutoBit != 0 {
		if err := r.Write(h.Ctrl, ctrl&^sensors.AutoBit); err != nil {
			return err
		}
	}
	if err := r.Write(h.Duty, pctToDuty(o.Pct)); err != nil {
		return err
	}
	log(fmt.Sprintf("set header %d to %d %% for %d s", h.N, o.Pct, o.Seconds))
	zero := 0
	tick := time.NewTicker(o.Tick)
	defer tick.Stop()
	for i := 0; i < o.Seconds; i++ {
		select {
		case <-ctx.Done():
			return errors.New("interrupted")
		case <-tick.C:
		}
		if t := o.CPUTemp(); t == nil {
			return errors.New("CPU temperature unreadable: aborted")
		} else if *t >= o.CPULimit {
			return fmt.Errorf("CPU at %.0f °C (limit %.0f): aborted", *t, o.CPULimit)
		}
		rpm := rpmOf()
		log(fmt.Sprintf("%2d s: %d rpm", i+1, rpm))
		if rpm == 0 {
			if zero++; zero >= 2 {
				return errors.New("the fan stalled (0 rpm twice): aborted")
			}
		} else {
			zero = 0
		}
	}
	return nil
}

func mode(ctrl byte) string {
	if ctrl&sensors.AutoBit != 0 {
		return "automatic"
	}
	return "manual"
}

func restore(r Regs, s saved) error {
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

// Restore puts back what a killed test left behind, from the restore file.
func Restore(r Regs, path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("nothing to restore")
	}
	if err != nil {
		return err
	}
	var s saved
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if err := restore(r, s); err != nil {
		return err
	}
	return os.Remove(path)
}

func writeSaved(path string, s saved) error {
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
