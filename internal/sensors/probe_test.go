package sensors

import (
	"errors"
	"path/filepath"
	"testing"
)

type fakeIO struct {
	id       uint16
	unlocked bool
	index    byte
	seq      []byte
	left     bool
}

func (f *fakeIO) Out(port uint16, v byte) error {
	if port == 0x2e {
		if !f.unlocked {
			f.seq = append(f.seq, v)
			if len(f.seq) == 4 && f.seq[0] == 0x87 && f.seq[1] == 0x01 && f.seq[2] == 0x55 && f.seq[3] == 0x55 {
				f.unlocked, f.seq = true, nil
			}
			return nil
		}
		f.index = v
	}
	if port == 0x2f && f.unlocked && f.index == 0x02 && v == 0x02 {
		f.unlocked, f.left = false, true
	}
	return nil
}

func (f *fakeIO) In(port uint16) (byte, error) {
	if port != 0x2f || !f.unlocked {
		return 0xff, nil
	}
	switch f.index {
	case 0x20:
		return byte(f.id >> 8), nil
	case 0x21:
		return byte(f.id), nil
	}
	return 0, nil
}

func TestProbeSuperIO(t *testing.T) {
	f := &fakeIO{id: 0x8613}
	p := Reader{}.ProbeSuperIO(f)
	if p.ChipID != "0x8613" || p.Chip != "IT8613E" || p.Port != "0x2e" || p.Error != "" {
		t.Errorf("probe %+v", p)
	}
	if !f.left {
		t.Error("configuration mode must be left again")
	}
}

func TestProbeSuperIONone(t *testing.T) {
	p := Reader{}.ProbeSuperIO(&fakeIO{id: 0xffff})
	if p.ChipID != "" || p.Error == "" {
		t.Errorf("no chip: %+v", p)
	}
	if p := (Reader{}).ProbeSuperIO(nil); p.Error == "" {
		t.Error("nil ports must report an error")
	}
}

func TestProbeLED(t *testing.T) {
	root := t.TempDir()
	write(t, root, "sys/class/i2c-dev/i2c-0/name", "SMBus I801 adapter at 0000:00:1f.4\n")
	write(t, root, "sys/class/i2c-dev/i2c-1/name", "Synopsys DesignWare I2C adapter\n")
	var gotDev string
	r := Reader{Sys: filepath.Join(root, "sys"), Dev: "/dev", ReadWord: func(dev string, a, c uint8) (uint16, error) {
		gotDev = dev
		if a != 0x3a || c != 0x5a {
			return 0, errors.New("wrong register")
		}
		return 0xc5b2, nil
	}}
	p := r.ProbeLED()
	if !p.Match || p.Bus != "i2c-0" || p.ChipID != "0xc5b2" || gotDev != "/dev/i2c-0" {
		t.Errorf("probe %+v dev %s", p, gotDev)
	}
	r.ReadWord = func(string, uint8, uint8) (uint16, error) { return 0, errors.New("EREMOTEIO") }
	if p := r.ProbeLED(); p.Match || p.Error == "" {
		t.Errorf("failed read: %+v", p)
	}
	if p := (Reader{Sys: filepath.Join(t.TempDir(), "none")}).ProbeLED(); p.Error == "" {
		t.Error("missing adapter must be an error")
	}
}
