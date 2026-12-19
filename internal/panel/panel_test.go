package panel

import (
	"errors"
	"testing"
)

type fakeMem map[uint64]uint32

func (f fakeMem) Read32(a uint64) (uint32, error) {
	v, ok := f[a]
	if !ok {
		return 0, errors.New("no such address")
	}
	return v, nil
}

func TestButtonsFor(t *testing.T) {
	for product, want := range map[string]string{
		"DXP2800": "DXP2800, DXP2800S, DXP4800, DXP4800S", "DXP4800 Plus": "DXP4800 Plus, DXP4800 Pro",
		"DXP6800 Pro": "DXP6800*, DXP8800*, FORT 6", "DXP4800 GT": "DXP4800 GT", "DXP2800 GT": "DXP2800 GT",
	} {
		s := ButtonsFor(product)
		if s == nil || s.Name != want {
			t.Errorf("%s: %v", product, s)
		}
	}
	for _, p := range []string{"DXP6800 Ultra", "DXP8800 Ultra", "DXP2800 Plus", "", "Unknown"} {
		if ButtonsFor(p) != nil {
			t.Errorf("%q must not match", p)
		}
	}
}

func TestReadPolarity(t *testing.T) {
	s := ButtonsFor("DXP4800") // same pads as the DXP2800, whose power button is an ACPI button
	// power active high, reset active low, both on bit 1
	b := s.Read(fakeMem{0xFD6A0980: 0x2, 0xFD6D0B50: 0x2})
	if b.Power == nil || !*b.Power || b.Reset == nil || *b.Reset {
		t.Fatalf("%+v", b)
	}
	b = s.Read(fakeMem{0xFD6A0980: 0x0, 0xFD6D0B50: 0x0})
	if *b.Power || !*b.Reset {
		t.Fatalf("%+v", b)
	}
	if b.Raw != "power=0x00000000 reset=0x00000000" {
		t.Fatal(b.Raw)
	}
}

func TestReadGT(t *testing.T) {
	// the vendor's unaligned address 0xFED81526 bit 0 is bit 16 of the word at 0xFED81524
	b := ButtonsFor("DXP4800 GT").Read(fakeMem{0xFED81524: 1 << 16, 0xFED81520: 1 << 16})
	if !*b.Power || *b.Reset {
		t.Fatalf("%+v", b)
	}
	// DXP2800 GT: power active low, no reset button
	b = ButtonsFor("DXP2800 GT").Read(fakeMem{0xFED81510: 0})
	if !*b.Power || b.Reset != nil || !b.NoReset {
		t.Fatalf("%+v", b)
	}
}

func TestReadUnreadable(t *testing.T) {
	b := ButtonsFor("DXP2800").Read(fakeMem{0xFD6A0980: 0xFFFFFFFF, 0xFD6D0B50: 0xFFFFFFFF})
	if b.Power != nil || b.Reset != nil || b.Error == "" {
		t.Fatalf("a masked pad is unreadable, not released: %+v", b)
	}
	b = ButtonsFor("DXP2800").Read(fakeMem{})
	if b.Power != nil || b.Error == "" {
		t.Fatalf("%+v", b)
	}
}

func TestACPIPowerIsNotRead(t *testing.T) {
	for _, p := range []string{"DXP2800", "DXP4800 Plus", "DXP8800 Plus"} {
		s := ButtonsFor(p)
		if !s.PowerACPI {
			t.Errorf("%s: the power button is an ACPI button", p)
		}
		b := s.Read(fakeMem{0xFD6A0980: 0x2, 0xFD6D0B50: 0x2, 0xFD6D0A10: 0x2, 0xFD6A0B40: 0x2})
		if b.Power != nil || !b.PowerACPI || b.Error != "" {
			t.Errorf("%s: %+v", p, b)
		}
		if b.Reset == nil {
			t.Errorf("%s: the reset button is still read", p)
		}
	}
	if ButtonsFor("DXP6800 Pro").PowerACPI || ButtonsFor("DXP4800").PowerACPI {
		t.Error("no evidence for these models: their pads stay in use")
	}
}
