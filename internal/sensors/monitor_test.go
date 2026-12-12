package sensors

import "testing"

// fakeChip simulates the Super-I/O config space (LDN 4 at base 0x0290) and the monitor's registers.
type fakeChip struct {
	sioIdx, ecIdx byte
	unlocked      bool
	seq           []byte
	ldn           byte
	regs          map[byte]byte
	writes        int
}

const fbase = 0x0290

func (f *fakeChip) Out(port uint16, v byte) error {
	switch port {
	case 0x2e:
		if !f.unlocked {
			f.seq = append(f.seq, v)
			if len(f.seq) == 4 && f.seq[0] == 0x87 && f.seq[3] == 0x55 {
				f.unlocked, f.seq = true, nil
			}
			return nil
		}
		f.sioIdx = v
	case 0x2f:
		if f.unlocked && f.sioIdx == 0x07 {
			f.ldn = v
		}
		if f.unlocked && f.sioIdx == 0x02 && v == 0x02 {
			f.unlocked = false
		}
	case fbase + 5:
		f.ecIdx = v
	case fbase + 6:
		f.writes++ // the monitor must never be written
	}
	return nil
}

func (f *fakeChip) In(port uint16) (byte, error) {
	switch port {
	case 0x2f:
		switch f.sioIdx {
		case 0x20:
			return 0x86, nil
		case 0x21:
			return 0x13, nil
		case 0x30:
			return 1, nil
		case 0x60:
			return fbase >> 8, nil
		case 0x61:
			return fbase & 0xff, nil
		}
	case fbase + 6:
		return f.regs[f.ecIdx], nil
	}
	return 0xff, nil
}

func TestMonitor(t *testing.T) {
	f := &fakeChip{regs: map[byte]byte{
		0x58: 0x90,
		// header 3: count 0x0e5d -> 1350000/(2*3677) = 183?  use 0x0400 -> 659 rpm
		0x0f: 0x00, 0x1a: 0x04, 0x73: 0x80, 0x17: 0x08,
		0x29: 46, 0x2a: 0x80,
	}}
	p := Reader{}.ProbeSuperIO(f)
	if p.Chip != "IT8613E" || p.Monitor == nil || p.Monitor.Error != "" {
		t.Fatalf("probe %+v monitor %+v", p, p.Monitor)
	}
	m := p.Monitor
	if m.Base != "0x0290" || !m.VendorOK || len(m.Fans) != 5 {
		t.Fatalf("monitor %+v", m)
	}
	h3 := m.Fans[2]
	if h3.RPM != 1350000/(2*0x400) || h3.DutyPct == nil || *h3.DutyPct != 50 || h3.Auto == nil || *h3.Auto {
		t.Errorf("header 3 %+v", h3)
	}
	if m.Fans[4].DutyPct != nil || m.Fans[0].Confirmed {
		t.Errorf("header 1/5 must be unconfirmed and header 5 without PWM: %+v %+v", m.Fans[0], m.Fans[4])
	}
	if m.Temps[0] == nil || *m.Temps[0] != 46 || m.Temps[1] != nil {
		t.Errorf("temps %v", m.Temps)
	}
	if f.writes != 0 {
		t.Errorf("the monitor was written %d times", f.writes)
	}
	if f.unlocked {
		t.Error("configuration mode left open")
	}
}

func TestMonitorWrongVendor(t *testing.T) {
	f := &fakeChip{regs: map[byte]byte{0x58: 0x12}}
	p := Reader{}.ProbeSuperIO(f)
	if p.Monitor == nil || p.Monitor.VendorOK || p.Monitor.Error == "" || len(p.Monitor.Fans) != 0 {
		t.Errorf("wrong vendor must stop before reading fans: %+v", p.Monitor)
	}
}

func TestOpenChip(t *testing.T) {
	f := &fakeChip{regs: map[byte]byte{0x58: 0x90, 0x0f: 0x00, 0x1a: 0x04}}
	locks := 0
	c, err := OpenChip(f, func() (func(), error) { locks++; return func() { locks-- }, nil })
	if err != nil {
		t.Fatal(err)
	}
	if locks != 0 {
		t.Errorf("lock not released: %d", locks)
	}
	if v, err := c.Read(0x58); err != nil || v != 0x90 {
		t.Errorf("read %v %v", v, err)
	}
	if m := c.Snapshot(); !m.VendorOK || len(m.Fans) != 5 {
		t.Errorf("snapshot %+v", m)
	}
	// A busy lock file is retried and then reported.
	busy := 0
	defer func(n int) { lockTries = n }(lockTries)
	lockTries = 3
	c2 := &Chip{io: f, base: fbase, lock: func() (func(), error) { busy++; return nil, errBusy }}
	if m := c2.Snapshot(); m.Error == "" || busy < 2 {
		t.Errorf("busy lock: %+v tries %d", m, busy)
	}
	if _, err := OpenChip(&fakeChip{regs: map[byte]byte{0x58: 0x12}}, nil); err == nil {
		t.Error("wrong vendor must not open")
	}
}

var errBusy = errString("busy")

type errString string

func (e errString) Error() string { return string(e) }
