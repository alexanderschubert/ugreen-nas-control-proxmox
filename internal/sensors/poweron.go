package sensors

import "fmt"

// PowerOn is what the IT8613E does when mains power returns after an outage, read only. The BIOS option of the same
// name (Power Loss) can override it: with the BIOS on Power On the box starts either way.
type PowerOn struct {
	Mode  string `json:"mode"`            // on, off, last or unknown
	Raw   string `json:"raw,omitempty"`   // F2 and F4 as read, for reports
	Error string `json:"error,omitempty"` // why nothing could be read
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
