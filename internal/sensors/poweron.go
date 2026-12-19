package sensors

import "fmt"

// PowerOn is what the IT8613E does when mains power returns after an outage, read only. The BIOS option of the same
// name (Power Loss) can override it: with the BIOS on Power On the box starts either way.
type PowerOn struct {
	Mode  string `json:"mode"`            // on, off, last or unknown
	Raw   string `json:"raw,omitempty"`   // F2 and F4 as read, for reports
	Error string `json:"error,omitempty"` // why nothing could be read or written
	// Settable: this model is released for writing (the service can set it).
	Settable bool `json:"settable"`
}

const (
	ldnPowerOn = 0x04 // the same logical device as the hardware monitor
	powerOnF2  = 0xf2
	powerOnF4  = 0xf4
)

// DecodePowerOn decodes F2 bit 5 and F4 bits 6:5 as (F2[5]<<2)|F4[6:5]: 1 = on, 3 = off, 7 = last. Anything else is
// unknown, because an older BIOS encodes the same bits differently. The table comes from the Unraid plugin (read on a
// DXP6800 Pro).
func DecodePowerOn(f2, f4 byte) PowerOn {
	p := PowerOn{Mode: "unknown", Raw: fmt.Sprintf("F2=%02x F4=%02x", f2, f4)}
	switch (f2&0x20)>>3 | (f4&0x60)>>5 {
	case 1:
		p.Mode = "on"
	case 3:
		p.Mode = "off"
	case 7:
		p.Mode = "last"
	}
	return p
}

// PowerOn reads the setting under the hardware lock.
func (c *Chip) PowerOn() PowerOn {
	var p PowerOn
	err := c.locked(func() error {
		r, err := readSIO(c.io, ldnPowerOn, powerOnF2, powerOnF4)
		if err == nil {
			p = DecodePowerOn(r[0], r[1])
		}
		return err
	})
	if err != nil {
		return PowerOn{Mode: "unknown", Error: err.Error()}
	}
	return p
}

const (
	powerOnF2Bit = 0x20 // F2[5]
	powerOnF4Bit = 0x20 // F4[5]
	powerOnF4Hi  = 0x40 // F4[6]
)

// EncodePowerOn changes only F2[5], F4[5] and F4[6]; every other bit is kept.
func EncodePowerOn(f2, f4 byte, mode string) (nf2, nf4 byte, ok bool) {
	nf2, nf4 = f2&^powerOnF2Bit, f4|powerOnF4Bit
	switch mode {
	case "on":
		nf4 &^= powerOnF4Hi
	case "off":
		nf4 |= powerOnF4Hi
	case "last":
		nf2 |= powerOnF2Bit
		nf4 |= powerOnF4Hi
	default:
		return f2, f4, false
	}
	return nf2, nf4, true
}

// SetPowerOn writes the wanted mode and reads it back. It starts only from a mode it can decode (on, off, last): an
// unknown value means this BIOS encodes the bits differently, and nothing is written then. Only F2 and F4 are
// written, F2 first, and only when they change.
func (c *Chip) SetPowerOn(mode string) error {
	return c.locked(func() error {
		return sioSession(c.io, ldnPowerOn, func(rd func(byte) byte, wr func(byte, byte) error) error {
			f2, f4 := rd(powerOnF2), rd(powerOnF4)
			cur := DecodePowerOn(f2, f4)
			if cur.Mode == "unknown" {
				return fmt.Errorf("the setting reads as unknown (%s): this BIOS may encode it differently, nothing was written", cur.Raw)
			}
			n2, n4, ok := EncodePowerOn(f2, f4, mode)
			if !ok {
				return fmt.Errorf("unknown mode %q", mode)
			}
			if n2 != f2 {
				if err := wr(powerOnF2, n2); err != nil {
					return err
				}
			}
			if n4 != f4 {
				if err := wr(powerOnF4, n4); err != nil {
					return err
				}
			}
			if got := DecodePowerOn(rd(powerOnF2), rd(powerOnF4)); got.Mode != mode {
				return fmt.Errorf("read back %s (%s), wanted %s", got.Mode, got.Raw, mode)
			}
			return nil
		})
	})
}
