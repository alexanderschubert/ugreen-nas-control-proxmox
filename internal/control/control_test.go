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
