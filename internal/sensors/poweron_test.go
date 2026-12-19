package sensors

import "testing"

func TestDecodePowerOn(t *testing.T) {
	for _, c := range []struct {
		f2, f4 byte
		mode   string
	}{
		{0x00, 0x20, "on"},
		{0x00, 0x60, "off"},
		{0x20, 0x60, "last"},
		{0x00, 0x00, "unknown"},
		{0x20, 0x20, "unknown"},
	} {
		if got := DecodePowerOn(c.f2, c.f4).Mode; got != c.mode {
			t.Errorf("F2=%02x F4=%02x: %s, want %s", c.f2, c.f4, got, c.mode)
		}
	}
	if DecodePowerOn(0x20, 0x61).Raw != "F2=20 F4=61" {
		t.Fatal("raw")
	}
}

// sioFake is a Super-I/O at 0x2e with chip id 0x8613 and writable registers; it records which ones were written.
type sioFake struct {
	idx      byte
	unlocked bool
	seq      []byte
	regs     map[byte]byte
	written  []byte
	stick    bool // a write does not take
}

func (f *sioFake) Out(port uint16, v byte) error {
	switch port {
	case 0x2e:
		if !f.unlocked {
			f.seq = append(f.seq, v)
			if len(f.seq) == 4 {
				f.unlocked, f.seq = true, nil
			}
			return nil
		}
		f.idx = v
	case 0x2f:
		if f.idx == 0x02 && v == 0x02 {
			f.unlocked = false
			return nil
		}
		if f.idx == 0xf2 || f.idx == 0xf4 {
			f.written = append(f.written, f.idx)
			if !f.stick {
				f.regs[f.idx] = v
			}
		}
	}
	return nil
}

func (f *sioFake) In(port uint16) (byte, error) {
	switch f.idx {
	case 0x20:
		return 0x86, nil
	case 0x21:
		return 0x13, nil
	}
	return f.regs[f.idx], nil
}

func TestSetPowerOn(t *testing.T) {
	f := &sioFake{regs: map[byte]byte{0xf2: 0x01, 0xf4: 0x21}} // on, other bits set
	c := &Chip{io: f, lock: func() (func(), error) { return func() {}, nil }}
	if err := c.SetPowerOn("last"); err != nil {
		t.Fatal(err)
	}
	if f.regs[0xf2] != 0x21 || f.regs[0xf4] != 0x61 {
		t.Fatalf("F2=%02x F4=%02x: other bits must stay", f.regs[0xf2], f.regs[0xf4])
	}
	if len(f.written) != 2 || f.written[0] != 0xf2 {
		t.Fatalf("writes %v, want F2 then F4", f.written)
	}
	f.written = nil
	if err := c.SetPowerOn("last"); err != nil || len(f.written) != 0 {
		t.Fatalf("an unchanged value must not be written: %v %v", err, f.written)
	}
}

func TestSetPowerOnUnknownWritesNothing(t *testing.T) {
	f := &sioFake{regs: map[byte]byte{0xf2: 0x00, 0xf4: 0x00}}
	c := &Chip{io: f, lock: func() (func(), error) { return func() {}, nil }}
	if err := c.SetPowerOn("on"); err == nil || len(f.written) != 0 {
		t.Fatalf("err %v writes %v", err, f.written)
	}
}

func TestSetPowerOnVerifies(t *testing.T) {
	f := &sioFake{regs: map[byte]byte{0xf2: 0x00, 0xf4: 0x20}, stick: true}
	c := &Chip{io: f, lock: func() (func(), error) { return func() {}, nil }}
	if err := c.SetPowerOn("off"); err == nil {
		t.Fatal("a write that did not take must be an error")
	}
}
