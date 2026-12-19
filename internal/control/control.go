// Package control is the fan controller: every tick it asks the curve what the fan should do and writes that to one
// fan header of the IT8613E. It follows the daemon of the Unraid plugin (MIT): speed goes up at once and comes down by at
// most stepDown percent per tick, nothing is written below the floor, the header's state before the takeover is kept in
// memory and in a file on tmpfs, handed back on every exit and whenever control is switched off, and a fan that reads
// 0 rpm while driven is handed back to the chip's own automatic mode.
package control

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/curve"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/regstate"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
)

const (
	// StepDown is the most the speed falls per tick, so the fan does not hunt.
	StepDown = 2
	// StallTicks of 0 rpm while driven count as a stall.
	StallTicks = 8
	// StallMinPct: below this the fan may not turn at all, so no stall is reported.
	StallMinPct = 20
	// Retry is how long a stalled fan stays with the chip's automatic mode before control tries again.
	Retry = 5 * time.Minute
)

// Inputs are the temperatures the curve follows. A nil result means not readable.
type Inputs interface {
	CPU() *float64
	DiskMax() *float64
}

// Settings are what the page sets, read before every tick.
type Settings struct {
	Enabled bool
	Mode    string
	MinPct  float64
	Curve   []curve.Point // nil for BIOS mode
	Limits  curve.Limits
	// Deadband holds the speed while the target moves by less than this many percent (0: off).
	Deadband int
	// Quiet caps the speed in a window of the day (never below the floor or the lowest speed, never for an emergency).
	Quiet curve.Quiet
}

// Status is what the page shows.
type Status struct {
	Enabled    bool   `json:"enabled"`
	Active     bool   `json:"active"`           // the header is held in manual mode by this program
	Header     int    `json:"header,omitempty"` // the fan header this controller drives
	TargetPct  *int   `json:"target_pct,omitempty"`
	AppliedPct *int   `json:"applied_pct,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Stalled    bool   `json:"stalled"`
	// Quiet says that a quiet window covers now; QuietPct is its cap.
	Quiet    bool   `json:"quiet,omitempty"`
	QuietPct *int   `json:"quiet_pct,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Controller drives one header.
type Controller struct {
	mu        sync.Mutex
	chip      regstate.Regs
	h         sensors.Header
	floor     int
	statePath string
	in        Inputs
	logf      func(string, ...any)
	now       func() time.Time

	active   bool
	saved    regstate.Saved
	current  int // duty percent last written, -1 before the first write
	zero     int
	held     int // the target the deadband took last, -1 for none
	blocked  time.Time
	st       Status
	lastMode string
}

// New builds a controller for header h; floor is the lowest percent ever written.
func New(chip regstate.Regs, h sensors.Header, floor int, statePath string, in Inputs, logf func(string, ...any)) *Controller {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	c := &Controller{chip: chip, h: h, floor: floor, statePath: statePath, in: in, logf: logf, now: time.Now, current: -1, held: -1}
	c.st.Header = h.N
	return c
}

// Status is a copy of the last tick's result.
func (c *Controller) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.st
}

func pctToDuty(p int) byte { return byte((p*255 + 50) / 100) }

// Smooth: up at once, down at most StepDown per tick.
func Smooth(current, target int) int {
	if current < 0 || target >= current {
		return target
	}
	if current-target > StepDown {
		return current - StepDown
	}
	return target
}

func ip(v int) *int { return &v }

// Step does one tick.
func (c *Controller) Step(s Settings) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.st.Enabled = s.Enabled
	c.st.Error = ""
	if !s.Enabled || s.Curve == nil {
		c.releaseLocked("control is off")
		return
	}
	if now := c.now(); now.Before(c.blocked) {
		c.st.Stalled, c.st.Reason = true, "the fan stalled; the chip's automatic mode drives it until control tries again"
		return
	}
	c.st.Stalled = false
	if !c.active {
		if err := c.takeover(); err != nil {
			c.fail(err)
			return
		}
	}
	d := curve.Target(s.Curve, curve.Input{CPU: c.in.CPU(), DiskMax: c.in.DiskMax()}, s.Limits, s.MinPct)
	target := int(math.Round(d.Pct))
	if !d.Emergency && target < c.floor {
		target = c.floor
	}
	if target > 100 {
		target = 100
	}
	// After the curve: the deadband, then the cap of the quiet window. An emergency passes both untouched.
	c.st.Quiet, c.st.QuietPct = false, nil
	if d.Emergency {
		c.held = -1
	} else {
		target, c.held = curve.Deadband(c.held, target, s.Deadband)
		if s.Quiet.Active(c.now()) {
			capPct := max(s.Quiet.Pct, c.floor, int(math.Ceil(s.MinPct)))
			c.st.Quiet, c.st.QuietPct = true, ip(capPct)
			if target > capPct {
				target = capPct
			}
		}
	}
	applied := Smooth(c.current, target)
	if applied != c.current {
		if err := c.chip.Write(c.h.Duty, pctToDuty(applied)); err != nil {
			c.fail(err)
			return
		}
		c.current = applied
	}
	c.st.TargetPct, c.st.AppliedPct, c.st.Reason, c.st.Active = ip(target), ip(applied), d.Reason, true
	c.checkStall(applied)
}

func (c *Controller) checkStall(pct int) {
	lo, e1 := c.chip.Read(c.h.TachLo)
	hi, e2 := c.chip.Read(c.h.TachHi)
	if e1 != nil || e2 != nil {
		return
	}
	rpm := sensors.RPMFromCount(int(hi)<<8 | int(lo))
	if rpm > 0 || pct < StallMinPct {
		c.zero = 0
		return
	}
	if c.zero++; c.zero < StallTicks {
		return
	}
	c.logf("fan header %d reads 0 rpm at %d %%: handing it back to the chip's automatic mode", c.h.N, pct)
	c.releaseLocked("the fan stalled")
	c.blocked = c.now().Add(Retry)
	c.st.Stalled = true
}

// takeover keeps the header's current state, then switches it to manual. The state is written to the file before the
// first register write.
func (c *Controller) takeover() error {
	ctrl, err := c.chip.Read(c.h.Ctrl)
	if err != nil {
		return err
	}
	duty, err := c.chip.Read(c.h.Duty)
	if err != nil {
		return err
	}
	c.saved = regstate.Saved{Header: c.h.N, CtrlReg: c.h.Ctrl, DutyReg: c.h.Duty, Ctrl: ctrl, Duty: duty}
	if err := regstate.Write(c.statePath, c.saved); err != nil {
		return fmt.Errorf("cannot keep the restore file, nothing was written: %w", err)
	}
	c.active, c.current, c.zero, c.held = true, -1, 0, -1
	if ctrl&sensors.AutoBit != 0 {
		if err := c.chip.Write(c.h.Ctrl, ctrl&^sensors.AutoBit); err != nil {
			return err
		}
	}
	c.logf("fan header %d taken over (was control 0x%02x, duty 0x%02x)", c.h.N, ctrl, duty)
	return nil
}

func (c *Controller) fail(err error) {
	c.st.Error = err.Error()
	c.logf("fan control: %v", err)
	if c.active {
		c.releaseLocked("error")
		c.st.Error = err.Error()
	}
}

// releaseLocked hands the header back. A failed restore keeps the state file so -fan-restore can finish it.
func (c *Controller) releaseLocked(why string) {
	if c.active {
		if err := regstate.Put(c.chip, c.saved); err != nil {
			c.st.Error = "restore failed: " + err.Error()
			c.logf("restoring header %d failed: %v (state file kept)", c.h.N, err)
			return
		}
		_ = removeFile(c.statePath)
		c.logf("fan header %d handed back (%s)", c.h.N, why)
	}
	c.active, c.current, c.zero, c.held = false, -1, 0, -1
	c.st.Active, c.st.TargetPct, c.st.AppliedPct, c.st.Quiet, c.st.QuietPct = false, nil, nil, false, nil
	c.st.Reason = why
	if why != "the fan stalled" {
		c.st.Stalled = false
	}
}

// Release hands the header back; used on shutdown. It retries a few times.
func (c *Controller) Release() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var err error
	for i := 0; i < 3; i++ {
		c.st.Error = ""
		c.releaseLocked("service stopped")
		if c.st.Error == "" {
			return nil
		}
		err = errors.New(c.st.Error)
		time.Sleep(200 * time.Millisecond)
	}
	return err
}

// Run steps every tick until ctx ends, then hands the header back.
func (c *Controller) Run(ctx context.Context, get func() Settings, tick time.Duration) {
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		c.Step(get())
		select {
		case <-ctx.Done():
			if err := c.Release(); err != nil {
				c.logf("fan header NOT handed back: %v", err)
			}
			return
		case <-t.C:
		}
	}
}
