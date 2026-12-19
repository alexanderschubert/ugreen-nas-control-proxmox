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
