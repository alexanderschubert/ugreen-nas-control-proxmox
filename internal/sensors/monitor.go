package sensors

import "fmt"

// Header is one fan header of the IT8613E: tach registers, duty register and control register
// (register map as used by the Unraid plugin; headers 1 and 5 are unconfirmed there).
type header struct {
	n                 int
	tachLo, tachHi    byte
	duty, ctrl        byte
	confirmed, hasPWM bool
}

var it8613Headers = []header{
	{1, 0x0d, 0x18, 0x63, 0x15, false, true},
	{2, 0x0e, 0x19, 0x6b, 0x16, true, true},
	{3, 0x0f, 0x1a, 0x73, 0x17, true, true},
	{4, 0x80, 0x81, 0x7b, 0x1e, true, true},
	{5, 0x82, 0x4c, 0, 0, false, false},
}

var it8613Temps = []byte{0x29, 0x2a, 0x2b}

// FanReading is what one header shows right now.
type FanReading struct {
	Header    int    `json:"header"`
	RPM       int    `json:"rpm"`
	DutyPct   *int   `json:"duty_pct,omitempty"`
	Auto      *bool  `json:"auto,omitempty"`
	Confirmed bool   `json:"confirmed"`
	Note      string `json:"note,omitempty"`
}

// Monitor is the hardware monitor of the IT8613E, read through its index/data ports. Read only.
type Monitor struct {
	Base     string       `json:"base,omitempty"`
	VendorOK bool         `json:"vendor_ok"`
	Fans     []FanReading `json:"fans"`
	Temps    []*int       `json:"temps"`
	Error    string       `json:"error,omitempty"`
}

const (
	sioIndexReg  = 0x07
	ldnMonitor   = 0x04
	hwmVendorReg = 0x58
	hwmVendorITE = 0x90
)

// readMonitor finds where the BIOS put the hardware monitor (logical device 4), then reads the fan and temperature
// registers. Entering and leaving the configuration mode is the same as for the chip ID; selecting the logical
// device only chooses which registers the next reads show.
func readMonitor(io PortIO, sio uint16) Monitor {
	m := Monitor{Fans: []FanReading{}, Temps: []*int{}}
	data := sio + 1
	key := byte(0x55)
	if sio == 0x4e {
		key = 0xaa
	}
	for _, v := range []byte{0x87, 0x01, 0x55, key} {
		if err := io.Out(sio, v); err != nil {
			m.Error = err.Error()
			return m
		}
	}
	rd := func(reg byte) byte {
		io.Out(sio, reg)
		b, _ := io.In(data)
		return b
	}
	io.Out(sio, sioIndexReg)
	io.Out(data, ldnMonitor)
	active := rd(0x30)
	base := uint16(rd(0x60))<<8 | uint16(rd(0x61))
	io.Out(sio, 0x02)
	io.Out(data, 0x02)
	if active&1 == 0 || base == 0 || base == 0xffff {
		m.Error = "hardware monitor is not enabled by the BIOS"
		return m
	}
	m.Base = fmt.Sprintf("0x%04x", base)
	ec := func(reg byte) (byte, error) {
		if err := io.Out(base+5, reg); err != nil {
			return 0, err
		}
		return io.In(base + 6)
	}
	v, err := ec(hwmVendorReg)
	if err != nil {
		m.Error = err.Error()
		return m
	}
	m.VendorOK = v == hwmVendorITE
	if !m.VendorOK {
		m.Error = fmt.Sprintf("vendor register reads 0x%02x, not 0x%02x", v, hwmVendorITE)
		return m
	}
	for _, h := range it8613Headers {
		lo, e1 := ec(h.tachLo)
		hi, e2 := ec(h.tachHi)
		if e1 != nil || e2 != nil {
			m.Error = "tach read failed"
			return m
		}
		f := FanReading{Header: h.n, RPM: rpmFromCount(int(hi)<<8 | int(lo)), Confirmed: h.confirmed}
		if h.hasPWM {
			if d, err := ec(h.duty); err == nil {
				pct := int(d) * 100 / 255
				f.DutyPct = &pct
			}
			if c, err := ec(h.ctrl); err == nil {
				auto := c&0x80 != 0
				f.Auto = &auto
			}
		} else {
			f.Note = "no PWM output known"
		}
		m.Fans = append(m.Fans, f)
	}
	for _, reg := range it8613Temps {
		b, err := ec(reg)
		t := int(int8(b))
		if err != nil || b == 0x80 || t <= 0 || t > 125 {
			m.Temps = append(m.Temps, nil)
			continue
		}
		m.Temps = append(m.Temps, &t)
	}
	return m
}

// rpmFromCount: 0, 0xffff and 0x0fff mean no reading.
func rpmFromCount(count int) int {
	if count == 0 || count == 0xffff || count == 0x0fff {
		return 0
	}
	return 1350000 / (2 * count)
}
