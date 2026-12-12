package led

import (
	"errors"
	"testing"
	"time"
)

type wr struct {
	cmd     byte
	size    uint32
	payload []byte
}

type fakeIO struct {
	writes     []wr
	ack        byte
	failAll    bool
	failFrames map[uint32]bool
}

func (f *fakeIO) WriteBlock(c byte, size uint32, p []byte) error {
	if f.failAll || f.failFrames[size] {
		return errors.New("EREMOTEIO")
	}
	f.writes = append(f.writes, wr{c, size, append([]byte(nil), p...)})
	return nil
}
func (f *fakeIO) ReadReg(byte) (byte, error) { return f.ack, nil }

func ctl(f *fakeIO, idxFirst bool) *Controller {
	c := NewController(f, idxFirst)
	c.sleep = func(time.Duration) {}
	return c
}

func TestLegacyPacket(t *testing.T) {
	// colour 255 0 0 for LED id 2: ID, header a0 01 00 00, op 02, 255 0 0 0, checksum over all but the ID
	got := frameLegacy.build(2, cmdColor, [4]byte{255, 0, 0, 0})
	sum := 0xa0 + 0x01 + 0x02 + 255
	want := []byte{2, 0xa0, 0x01, 0, 0, 0x02, 255, 0, 0, 0, byte(sum >> 8), byte(sum)}
	if string(got) != string(want) {
		t.Errorf("legacy %v want %v", got, want)
	}
}

func TestIdxPacket(t *testing.T) {
	got := frameIdx.build(2, cmdBrightness, [4]byte{128})
	sum := 0xa0 + 0x01 + 0x01 + 128
	want := []byte{0xa0, 0x01, 0, 0, 0x01, 128, 0, 0, 0, byte(sum >> 8), byte(sum)}
	if string(got) != string(want) {
		t.Errorf("idx %v want %v", got, want)
	}
}

func TestApplyStatic(t *testing.T) {
	f := &fakeIO{ack: 1}
	c := ctl(f, false)
	if err := c.Apply("disk1", Look{R: 0, G: 255, B: 0, Brightness: 200, Effect: "static"}); err != nil {
		t.Fatal(err)
	}
	if len(f.writes) != 3 {
		t.Fatalf("colour, brightness, on: %d writes", len(f.writes))
	}
	for _, w := range f.writes {
		if w.cmd != 2 || w.size != smbusI2CBlockData || w.payload[0] != 2 {
			t.Errorf("write %+v: register must be the LED id 2 with the legacy frame", w)
		}
	}
	if f.writes[2].payload[5] != cmdOnOff || f.writes[2].payload[6] != 1 {
		t.Errorf("last write must switch on: %v", f.writes[2].payload)
	}
}

func TestEffects(t *testing.T) {
	f := &fakeIO{ack: 1}
	c := ctl(f, false)
	c.Apply("power", Look{Brightness: 100, Effect: "breath", OnMs: 100, OffMs: 100}) // below the minima
	last := f.writes[len(f.writes)-1].payload
	// 100 ms on and off are raised to 1000 ms on and 500 ms off: cycle 1500 (0x05dc), on 1000 (0x03e8)
	if last[5] != cmdBreath || last[6] != 0x05 || last[7] != 0xdc || last[8] != 0x03 || last[9] != 0xe8 {
		t.Errorf("breath timing clamped to the controller's minima: %v", last)
	}
	f.writes = nil
	c.Apply("power", Look{Effect: "off"})
	if len(f.writes) != 1 || f.writes[0].payload[5] != cmdOnOff || f.writes[0].payload[6] != 0 {
		t.Errorf("off: %+v", f.writes)
	}
}

func TestFrameFallbackAndMemory(t *testing.T) {
	f := &fakeIO{ack: 1, failFrames: map[uint32]bool{smbusI2CBlockData: true}}
	c := ctl(f, false)
	if err := c.Apply("netdev", Look{Effect: "static", Brightness: 10}); err != nil {
		t.Fatal(err)
	}
	if c.frames[0].name != "idx" {
		t.Error("the frame that worked must go first")
	}
	n := len(f.writes)
	c.Apply("netdev", Look{Effect: "static", Brightness: 10})
	if f.writes[n].size != smbusBlockData {
		t.Error("the next write must use the remembered frame")
	}
}

func TestNoAckFails(t *testing.T) {
	f := &fakeIO{ack: 0}
	if err := ctl(f, false).Apply("power", Look{Effect: "static"}); err == nil {
		t.Error("an unacknowledged command must fail")
	}
}

func TestIdxFirstFor(t *testing.T) {
	if IdxFirstFor("DXP2800", "EM_DXP2800_V1.0.26") || !IdxFirstFor("DXP2800", "DXP2800 V1.2 251215") || IdxFirstFor("DXP2800", "To be filled by O.E.M.") || IdxFirstFor("DXP4800", "x") {
		t.Error("frame order rule")
	}
}

func TestIDs(t *testing.T) {
	if id, _ := IDOf("disk2"); id != 3 {
		t.Errorf("disk2 id %d", id)
	}
	if _, err := IDOf("fan"); err == nil {
		t.Error("unknown LED must fail")
	}
}
