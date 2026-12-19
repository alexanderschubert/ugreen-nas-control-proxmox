package sensors

import "testing"

func TestDecodeWatchdog(t *testing.T) {
	for _, c := range []struct {
		ctrl, cfg, lo, hi byte
		state             string
		seconds           int
	}{
		{0x00, 0x80, 0xb4, 0, "armed", 180},            // DXP6800 Pro, BIOS watchdog on
		{0x01, 0x20, 0x38, 0, "not_counting", 56 * 60}, // BIOS watchdog off, stale value
		{0x00, 0x80, 0, 0, "off", 0},
		{0x00, 0x00, 0x02, 0x01, "armed", 258 * 60},
	} {
		w := DecodeWatchdog(c.ctrl, c.cfg, c.lo, c.hi)
		if w.State != c.state || w.Seconds != c.seconds {
			t.Errorf("%02x %02x: got %s %d, want %s %d", c.ctrl, c.cfg, w.State, w.Seconds, c.state, c.seconds)
		}
	}
}

func TestDecodeWatchdogRaw(t *testing.T) {
	if got := DecodeWatchdog(0, 0x80, 0xb4, 0).Raw; got != "0x71=00 0x72=80 0x73=b4 0x74=00" {
		t.Fatal(got)
	}
}
