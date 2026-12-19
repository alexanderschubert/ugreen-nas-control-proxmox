package control

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/curve"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/regstate"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
)

type fakeChip struct {
	regs   map[byte]byte
	rpmCnt int // raw tach count
	writes []byte
	failOn byte
}

func (f *fakeChip) Read(r byte) (byte, error) {
	switch r {
	case 0x0f:
		return byte(f.rpmCnt), nil
	case 0x1a:
		return byte(f.rpmCnt >> 8), nil
	}
	return f.regs[r], nil
}
func (f *fakeChip) Write(r, v byte) error {
	if f.failOn == r {
		f.failOn = 0 // fails once
		return errFail
	}
	f.regs[r] = v
	f.writes = append(f.writes, r)
	return nil
}

type errS string

func (e errS) Error() string { return string(e) }

const errFail = errS("write failed")

type in struct{ cpu, disk *float64 }

func (i *in) CPU() *float64     { return i.cpu }
func (i *in) DiskMax() *float64 { return i.disk }

func f(v float64) *float64 { return &v }

func setup(t *testing.T) (*Controller, *fakeChip, *in) {
	chip := &fakeChip{regs: map[byte]byte{0x17: 0x88, 0x73: 0x3a}, rpmCnt: 1350000 / (2 * 900)}
	i := &in{cpu: f(45), disk: f(36)}
	h, _ := sensors.HeaderByNumber(3)
	c := New(chip, h, 25, filepath.Join(t.TempDir(), "state.json"), i, nil)
	return c, chip, i
}

func std() Settings {
	return Settings{Enabled: true, Mode: "standard", MinPct: 20, Curve: curve.Presets["standard"], Limits: curve.Limits{CPU: 90, Disk: 55}}
}

func TestSmooth(t *testing.T) {
	if Smooth(-1, 30) != 30 || Smooth(30, 60) != 60 || Smooth(60, 30) != 58 || Smooth(31, 30) != 30 {
		t.Error("smooth rules")
	}
}

func TestTakeoverAndFloor(t *testing.T) {
	c, chip, _ := setup(t)
	c.Step(std()) // CPU 45 -> standard curve 32.5 -> 33 %
	st := c.Status()
	if !st.Active || st.TargetPct == nil || *st.TargetPct != 33 || *st.AppliedPct != 33 {
		t.Fatalf("status %+v", st)
	}
	if chip.regs[0x17]&0x80 != 0 {
		t.Error("header must be manual")
	}
	if chip.regs[0x73] != 84 { // 33 % of 255
		t.Errorf("duty %d", chip.regs[0x73])
	}
	if !regstate.Exists(c.statePath) {
		t.Error("state file must exist while the header is held")
	}
}

func TestFloorHolds(t *testing.T) {
	c, chip, i := setup(t)
	i.cpu, i.disk = f(30), f(30) // curve gives 25; the floor is 25, but quiet mode would give 20
	s := std()
	s.Curve = curve.Presets["quiet"]
	c.Step(s)
	if *c.Status().AppliedPct != 25 || chip.regs[0x73] != pctToDuty(25) {
		t.Errorf("floor: %+v duty %d", c.Status(), chip.regs[0x73])
	}
}

func TestRampDownAndUp(t *testing.T) {
	c, _, i := setup(t)
	i.cpu = f(65)
	c.Step(std()) // standard at 65: 82.5 -> 83
	hi := *c.Status().AppliedPct
	i.cpu = f(40)
	c.Step(std())
	if got := *c.Status().AppliedPct; got != hi-StepDown {
		t.Errorf("down: %d after %d", got, hi)
	}
	i.cpu = f(68)
	c.Step(std())
	if *c.Status().AppliedPct <= hi-StepDown {
		t.Error("up must follow the curve at once")
	}
}

func TestEmergency(t *testing.T) {
	c, chip, i := setup(t)
	c.Step(std())
	i.cpu = nil
	c.Step(std())
	if *c.Status().AppliedPct != 100 || chip.regs[0x73] != 255 {
		t.Errorf("unreadable CPU must give 100 %%: %+v", c.Status())
	}
	i.cpu, i.disk = f(40), f(56)
	c.Step(std())
	if c.Status().Reason != "disk limit reached" {
		t.Errorf("reason %q", c.Status().Reason)
	}
}

func TestOffHandsBack(t *testing.T) {
	c, chip, _ := setup(t)
	c.Step(std())
	s := std()
	s.Enabled = false
	c.Step(s)
	if chip.regs[0x17] != 0x88 || chip.regs[0x73] != 0x3a {
		t.Errorf("registers not restored: %#x %#x", chip.regs[0x17], chip.regs[0x73])
	}
	if c.Status().Active || regstate.Exists(c.statePath) {
		t.Error("state must be cleared")
	}
	// BIOS mode (no curve) also hands back.
	c.Step(std())
	s = std()
	s.Curve = nil
	c.Step(s)
	if chip.regs[0x17] != 0x88 {
		t.Error("bios mode must hand back")
	}
}

func TestStall(t *testing.T) {
	c, chip, _ := setup(t)
	now := time.Now()
	c.now = func() time.Time { return now }
	chip.rpmCnt = 0xffff // reads 0 rpm
	for i := 0; i < StallTicks; i++ {
		c.Step(std())
	}
	st := c.Status()
	if !st.Stalled || st.Active || chip.regs[0x17] != 0x88 {
		t.Fatalf("stall: %+v ctrl %#x", st, chip.regs[0x17])
	}
	c.Step(std()) // blocked
	if c.Status().Active {
		t.Error("must stay with the chip's automatic mode while blocked")
	}
	chip.rpmCnt = 1350000 / (2 * 900)
	now = now.Add(Retry + time.Second)
	c.Step(std())
	if !c.Status().Active || c.Status().Stalled {
		t.Errorf("must try again: %+v", c.Status())
	}
}

func TestWriteErrorReleases(t *testing.T) {
	c, chip, _ := setup(t)
	c.Step(std())
	chip.failOn = 0x73
	i := &in{cpu: f(70), disk: f(36)}
	c.in = i
	chip.regs[0x73] = 0x10
	c.Step(std())
	if c.Status().Error == "" || c.Status().Active {
		t.Errorf("a failed write must release: %+v", c.Status())
	}
}

func TestReleaseOnShutdown(t *testing.T) {
	c, chip, _ := setup(t)
	c.Step(std())
	if err := c.Release(); err != nil {
		t.Fatal(err)
	}
	if chip.regs[0x17] != 0x88 || chip.regs[0x73] != 0x3a {
		t.Error("shutdown must restore")
	}
}

func night(t *testing.T) (curve.Quiet, func(c *Controller, h int)) {
	t.Helper()
	q := curve.Quiet{Enabled: true, From: "23:00", To: "07:00", Pct: 40}
	set := func(c *Controller, h int) {
		c.now = func() time.Time { return time.Date(2026, 12, 14, h, 0, 0, 0, time.Local) }
	}
	return q, set
}

func TestQuietCapsTheFan(t *testing.T) {
	c, _, i := setup(t)
	q, at := night(t)
	i.cpu = f(65) // standard at 65 asks for about 83 %
	s := std()
	s.Quiet = q
	at(c, 12)
	c.Step(s)
	if c.Status().Quiet || *c.Status().AppliedPct < 80 {
		t.Errorf("at noon the window is off: %+v", c.Status())
	}
	at(c, 23)
	c.Step(s)
	st := c.Status()
	if !st.Quiet || st.QuietPct == nil || *st.QuietPct != 40 || *st.TargetPct != 40 {
		t.Errorf("at night the cap is 40 %%: %+v", st)
	}
	if got := *st.AppliedPct; got != *c.Status().AppliedPct || got > 83 {
		t.Errorf("applied %d", got)
	}
}

func TestQuietNeverGoesBelowTheFloorOrTheLowestSpeed(t *testing.T) {
	c, _, i := setup(t)
	q, at := night(t)
	i.cpu = f(65)
	s := std()
	s.Quiet, s.MinPct = q, 20
	s.Quiet.Pct = 20 // below the floor of 25
	at(c, 23)
	c.Step(s)
	if *c.Status().QuietPct != 25 || *c.Status().TargetPct != 25 {
		t.Errorf("the floor is 25: %+v", c.Status())
	}
	s.MinPct = 45 // the lowest speed the user wants is above the cap
	c.Step(s)
	if *c.Status().QuietPct != 45 {
		t.Errorf("the lowest speed holds: %+v", c.Status())
	}
}

func TestEmergencyIgnoresQuietHoursAndTheDeadband(t *testing.T) {
	c, chip, i := setup(t)
	q, at := night(t)
	s := std()
	s.Quiet, s.Deadband = q, 5
	at(c, 23)
	c.Step(s)
	i.cpu = f(95) // above the limit of 90
	c.Step(s)
	if *c.Status().AppliedPct != 100 || chip.regs[0x73] != 255 || c.Status().Quiet {
		t.Errorf("an emergency runs at full speed in the quiet window: %+v", c.Status())
	}
}

func TestDeadbandHoldsSmallChanges(t *testing.T) {
	c, _, i := setup(t)
	s := std()
	s.Deadband = 6
	i.cpu = f(50)
	c.Step(s)
	first := *c.Status().TargetPct
	i.cpu = f(51) // a degree is a few percent on the standard curve
	c.Step(s)
	if *c.Status().TargetPct != first {
		t.Errorf("a small change is held: %d after %d", *c.Status().TargetPct, first)
	}
	i.cpu = f(60) // a big one is taken
	c.Step(s)
	if *c.Status().TargetPct <= first {
		t.Errorf("a big change is taken: %d", *c.Status().TargetPct)
	}
}

func TestQuietEndsWithTheControl(t *testing.T) {
	c, _, _ := setup(t)
	q, at := night(t)
	s := std()
	s.Quiet = q
	at(c, 23)
	c.Step(s)
	s.Enabled = false
	c.Step(s)
	if c.Status().Quiet || c.Status().QuietPct != nil {
		t.Errorf("handed back: %+v", c.Status())
	}
}

func TestStatusNamesHeader(t *testing.T) {
	h, _ := sensors.HeaderByNumber(3)
	c := New(nil, h, 25, "", nil, nil)
	if got := c.Status().Header; got != 3 {
		t.Fatalf("the status names the header it drives: %d", got)
	}
}
