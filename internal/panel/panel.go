// Package panel reads the front-panel buttons of UGREEN NAS models, read only. The pad addresses are facts from
// UGREEN's GPL-2.0-only drivers (ug_gpio_btn.c @c75c5ab, cited per entry); the code follows the MIT-licensed Unraid
// plugin (backend/internal/panel).
package panel

import (
	"errors"
	"strings"
)

// MemReader reads 32-bit words of physical memory. The buttons only get this, so they cannot write.
type MemReader interface {
	Read32(phys uint64) (uint32, error)
}

type matcher struct {
	exact  []string
	prefix []string
}

// ok selects a model by its DMI product name the way the vendor drivers do: strcmp (exact) or strncmp (prefix).
func (m matcher) ok(product string) bool {
	// DXP6800 Ultra and DXP8800 Ultra are newer than the vendor source; its prefixes would match them by accident.
	if strings.Contains(product, "Ultra") {
		return false
	}
	for _, e := range m.exact {
		if product == e {
			return true
		}
	}
	for _, p := range m.prefix {
		if strings.HasPrefix(product, p) {
			return true
		}
	}
	return false
}

// Pad is one button line: bit Bit of the 32-bit pad register at physical address Addr. The vendor reads some
// registers at an address that is not 4-byte aligned; we read the aligned word and shift the byte offset into the bit
// number, which selects the same bit on a little-endian CPU.
type Pad struct {
	Addr       uint64
	Bit        uint
	ActiveHigh bool
}

func (p Pad) word() uint64 { return p.Addr &^ 3 }
func (p Pad) bit() uint    { return p.Bit + uint(p.Addr&3)*8 }

// Pressed reports whether the button is held, from the register value w.
func (p Pad) Pressed(w uint32) bool { return (w>>p.bit())&1 == 1 == p.ActiveHigh }

// ButtonSpec is how one model exposes its power and reset button.
type ButtonSpec struct {
	Name  string
	Match matcher
	Power *Pad // nil: not readable by address
	Reset *Pad // nil: the model has no reset button
	Cite  string
	// PowerACPI: the power button of this model is a plain ACPI button, which the pad register does not follow. The
	// registers are then not read for it.
	PowerACPI bool
}

func pad(addr uint64, high bool) *Pad { return &Pad{Addr: addr, Bit: 1, ActiveHigh: high} }

// ButtonSpecs is in the vendor's if/else order (ug_gpio_btn.c:248-471@c75c5ab). Power is active high and reset active
// low everywhere except the DXP2800 GT, where power is active low on bit 16.
var ButtonSpecs = []ButtonSpec{
	{Name: "DXP2800, DXP2800S, DXP4800, DXP4800S", Match: matcher{exact: []string{"DXP2800", "DXP2800S", "DXP4800", "DXP4800S"}},
		Power: pad(0xFD6A0980, true), Reset: pad(0xFD6D0B50, false), Cite: "ug_gpio_btn.c:248-272"},
	{Name: "DXP4800 Plus, DXP4800 Pro", Match: matcher{prefix: []string{"DXP4800 Plus", "DXP4800 Pro"}},
		Power: pad(0xFD6A0980, true), Reset: pad(0xFD6D0A10, false), Cite: "ug_gpio_btn.c:274-299"},
	{Name: "DXP6800*, DXP8800*, FORT 6", Match: matcher{prefix: []string{"DXP6800", "DXP8800", "FORT 6"}},
		Power: pad(0xFD6A0B40, true), Reset: pad(0xFD6D0A10, false), Cite: "ug_gpio_btn.c:301-325"},
	{Name: "DXP480T Plus", Match: matcher{prefix: []string{"DXP480T Plus"}},
		Power: pad(0xFD6E0810, true), Reset: pad(0xFD6E0770, false), Cite: "ug_gpio_btn.c:326-350"},
	// The vendor comment says the iDX power key sits on ACPI and cannot be read by address, yet it lists one.
	{Name: "iDX6011*, iDX6012*", Match: matcher{prefix: []string{"iDX6011", "iDX6012"}},
		Power: pad(0xE0D20860, true), Reset: pad(0xE0D508A0, false), Cite: "ug_gpio_btn.c:351-375"},
	{Name: "DH2600", Match: matcher{prefix: []string{"DH2600"}},
		Power: pad(0xFD6D0B20, true), Reset: pad(0xFD6E0800, false), Cite: "ug_gpio_btn.c:376-399"},
	{Name: "DX4600*, DX4700*", Match: matcher{prefix: []string{"DX4600", "DX4700"}},
		Power: pad(0xFD6D0690, true), Reset: pad(0xFD6D0890, false), Cite: "ug_gpio_btn.c:400-423"},
	{Name: "DXP4800 GT", Match: matcher{exact: []string{"DXP4800 GT"}},
		Power: &Pad{Addr: 0xFED81526, Bit: 0, ActiveHigh: true}, Reset: &Pad{Addr: 0xFED81522, Bit: 0, ActiveHigh: false},
		Cite: "ug_gpio_btn.c:424-447"},
	// UGREEN's table lists a reset pad (0xFED8150C, bit 16), but an owner has no reset button or pinhole and the pad
	// only idles high (Unraid plugin issue 366).
	{Name: "DXP2800 GT", Match: matcher{exact: []string{"DXP2800 GT"}},
		Power: &Pad{Addr: 0xFED81510, Bit: 16, ActiveHigh: false}, Cite: "ug_gpio_btn.c:448-471"},
}

// acpiPower says that the power button of this product is an ACPI button (PNP0C0C). Seen on a DXP2800 (BIOS
// EM_DXP2800_V1.0.26, kernel 7.0 with Proxmox): a press with the power key held back by the system left the pad word
// 0xFD6A0980 unchanged while /proc/bus/input/devices lists the button as PNP0C0C/button. The Unraid plugin reports the
// same for the DXP4800 Plus and DXP8800 Plus (its issues 266 and 165).
func acpiPower(product string) bool {
	return product == "DXP2800" || strings.HasPrefix(product, "DXP4800 Plus") || strings.HasPrefix(product, "DXP8800 Plus")
}

// ButtonsFor is the entry for a DMI product name, or nil.
func ButtonsFor(product string) *ButtonSpec {
	for i := range ButtonSpecs {
		if ButtonSpecs[i].Match.ok(product) {
			s := ButtonSpecs[i]
			s.PowerACPI = acpiPower(product)
			return &s
		}
	}
	return nil
}

// Buttons is what the front panel reads right now. A nil Power or Reset means "not held" is not known: the button is
// unreadable or the model has none (NoReset).
type Buttons struct {
	Power   *bool `json:"power"`
	Reset   *bool `json:"reset"`
	NoReset bool  `json:"no_reset,omitempty"`
	// PowerACPI: the power button is an ACPI button and cannot be seen here; Power stays nil.
	PowerACPI bool   `json:"power_acpi,omitempty"`
	Raw       string `json:"raw,omitempty"` // the pad words as read, for reports
	Error     string `json:"error,omitempty"`
}

// padMasked is what a read of memory the bus does not answer returns. A real pad register has reserved bits that
// read 0, so it is never the value of a working pad.
const padMasked = 0xFFFFFFFF

var errMasked = errors.New("the pad registers read as 0xFFFFFFFF: the BIOS hides them or the bus does not answer")

// Read reads both pads once, no write.
func (s *ButtonSpec) Read(m MemReader) Buttons {
	var b Buttons
	read := func(name string, p *Pad) *bool {
		if p == nil {
			return nil
		}
		w, err := m.Read32(p.word())
		if err != nil {
			if b.Error == "" {
				b.Error = err.Error()
			}
			return nil
		}
		if b.Raw != "" {
			b.Raw += " "
		}
		b.Raw += name + "=" + hex32(w)
		if w == padMasked {
			if b.Error == "" {
				b.Error = errMasked.Error()
			}
			return nil
		}
		v := p.Pressed(w)
		return &v
	}
	if s.PowerACPI {
		b.PowerACPI = true
	} else {
		b.Power = read("power", s.Power)
	}
	b.NoReset = s.Reset == nil
	b.Reset = read("reset", s.Reset)
	return b
}

func hex32(w uint32) string {
	const d = "0123456789abcdef"
	out := []byte("0x00000000")
	for i := 9; i >= 2; i-- {
		out[i] = d[w&0xf]
		w >>= 4
	}
	return string(out)
}
