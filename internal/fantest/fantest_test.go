package fantest

import (
	"context"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/regstate"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fake struct {
	regs   map[byte]byte
	writes []byte
	count  func() int // raw tach count; 0xffff reads as no fan
}

func (f *fake) Read(r byte) (byte, error) {
	if r == 0x0f || r == 0x1a { // header 3 tach
		c := f.count()
		if r == 0x0f {
			return byte(c), nil
		}
		return byte(c >> 8), nil
	}
	return f.regs[r], nil
}
func (f *fake) Write(r, v byte) error { f.regs[r] = v; f.writes = append(f.writes, r); return nil }

func opts(t *testing.T) Options {
	cpu := 45.0
	return Options{Header: 3, Pct: 40, Seconds: 5, FloorPct: 25, CPULimit: 70, CPUTemp: func() *float64 { return &cpu },
		RestoreTo: filepath.Join(t.TempDir(), "restore.json"), Tick: time.Millisecond}
}

func newFake() *fake {
	// header 3 in automatic mode (bit 7), 23 % duty, about 840 rpm
	return &fake{regs: map[byte]byte{0x17: 0x88, 0x73: 0x3a}, count: func() int { return 1350000 / (2 * 840) }}
}

func TestRunRestores(t *testing.T) {
	f, o := newFake(), opts(t)
	if err := Run(context.Background(), f, o); err != nil {
		t.Fatal(err)
	}
	if f.regs[0x17] != 0x88 || f.regs[0x73] != 0x3a {
		t.Errorf("not restored: ctrl %#x duty %#x", f.regs[0x17], f.regs[0x73])
	}
	if _, err := os.Stat(o.RestoreTo); err == nil {
		t.Error("restore file must be removed after a clean restore")
	}
	// automatic to manual (control), the test duty, then duty and control back
	if want := []byte{0x17, 0x73, 0x73, 0x17}; string(f.writes) != string(want) {
		t.Errorf("writes %v, want %v", f.writes, want)
	}
}

func TestRefusals(t *testing.T) {
	cases := map[string]func(*Options){
		"header 1 unconfirmed": func(o *Options) { o.Header = 1 },
		"header 5 no pwm":      func(o *Options) { o.Header = 5 },
		"below floor":          func(o *Options) { o.Pct = 20 },
		"too long":             func(o *Options) { o.Seconds = 500 },
	}
	for name, mod := range cases {
		f, o := newFake(), opts(t)
		mod(&o)
		if err := Run(context.Background(), f, o); err == nil || len(f.writes) != 0 {
			t.Errorf("%s: err %v writes %v", name, err, f.writes)
		}
	}
}

func TestNoFanNoWrite(t *testing.T) {
	f, o := newFake(), opts(t)
	f.count = func() int { return 0xffff } // reads as 0 rpm
	if err := Run(context.Background(), f, o); err == nil || len(f.writes) != 0 {
		t.Errorf("header without a turning fan: err %v writes %v", err, f.writes)
	}
}

func TestHotCPUAborts(t *testing.T) {
	f, o := newFake(), opts(t)
	hot := 75.0
	o.CPUTemp = func() *float64 { return &hot }
	if err := Run(context.Background(), f, o); err == nil {
		t.Error("hot CPU must abort")
	}
	if f.regs[0x17] != 0x88 || f.regs[0x73] != 0x3a {
		t.Error("abort must restore")
	}
	o.CPUTemp = func() *float64 { return nil }
	f2 := newFake()
	if err := Run(context.Background(), f2, o); err == nil {
		t.Error("unreadable CPU must abort")
	}
}

func TestInterruptAndRestoreFile(t *testing.T) {
	f, o := newFake(), opts(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Run(ctx, f, o); err == nil || f.regs[0x73] != 0x3a {
		t.Errorf("interrupt: %v duty %#x", err, f.regs[0x73])
	}
	// A killed test: the restore file stays, a new test refuses, Restore puts it back.
	f2, o2 := newFake(), opts(t)
	regstate.Write(o2.RestoreTo, regstate.Saved{Header: 3, CtrlReg: 0x17, DutyReg: 0x73, Ctrl: 0x88, Duty: 0x3a})
	f2.regs[0x73], f2.regs[0x17] = 0x66, 0x00
	if err := Run(context.Background(), f2, o2); err == nil {
		t.Error("a restore file must block a new test")
	}
	if err := regstate.Restore(f2, o2.RestoreTo); err != nil || f2.regs[0x73] != 0x3a || f2.regs[0x17] != 0x88 {
		t.Errorf("restore: %v %+v", err, f2.regs)
	}
}
