package sensors

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// Header is one fan header of the IT8613E: tach registers, duty register and control register
// (register map as used by the Unraid plugin; headers 1 and 5 are unconfirmed there).
type Header struct {
	N              int
	TachLo, TachHi byte
	Duty, Ctrl     byte
	Confirmed      bool
	HasPWM         bool
}

// Headers is the register map of the five headers.
var Headers = []Header{
	{1, 0x0d, 0x18, 0x63, 0x15, false, true},
	{2, 0x0e, 0x19, 0x6b, 0x16, true, true},
	{3, 0x0f, 0x1a, 0x73, 0x17, true, true},
	{4, 0x80, 0x81, 0x7b, 0x1e, true, true},
	{5, 0x82, 0x4c, 0, 0, false, false},
}

// HeaderByNumber returns header n (1..5).
func HeaderByNumber(n int) (Header, bool) {
	for _, h := range Headers {
		if h.N == n {
			return h, true
		}
	}
	return Header{}, false
}

var lockTries = 40

var it8613Temps = []byte{0x29, 0x2a, 0x2b}

// AutoBit is set in a header's control register while the chip's own curve drives the fan.
const AutoBit = 0x80

// FanReading is what one header shows right now.
type FanReading struct {
	Header    int    `json:"header"`
	RPM       int    `json:"rpm"`
	DutyPct   *int   `json:"duty_pct,omitempty"`
	Auto      *bool  `json:"auto,omitempty"`
	Confirmed bool   `json:"confirmed"`
	Note      string `json:"note,omitempty"`
}

// Monitor is the hardware monitor of the IT8613E, read through its index/data ports.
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

// findBase finds where the BIOS put the hardware monitor (logical device 4). It enters the configuration mode,
// selects the logical device (which only chooses what the next reads show), reads the base and leaves again.
func findBase(io PortIO, sio uint16) (uint16, error) {
	data := sio + 1
	key := byte(0x55)
	if sio == 0x4e {
		key = 0xaa
	}
	for _, v := range []byte{0x87, 0x01, 0x55, key} {
		if err := io.Out(sio, v); err != nil {
			return 0, err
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
		return 0, errors.New("hardware monitor is not enabled by the BIOS")
	}
	return base, nil
}

func ecRead(io PortIO, base uint16, reg byte) (byte, error) {
	if err := io.Out(base+5, reg); err != nil {
		return 0, err
	}
	return io.In(base + 6)
}

// snapshot reads every fan header and temperature input with read.
func snapshot(read func(byte) (byte, error), base uint16) Monitor {
	m := Monitor{Base: fmt.Sprintf("0x%04x", base), Fans: []FanReading{}, Temps: []*int{}}
	v, err := read(hwmVendorReg)
	if err != nil {
		m.Error = err.Error()
		return m
	}
	m.VendorOK = v == hwmVendorITE
	if !m.VendorOK {
		m.Error = fmt.Sprintf("vendor register reads 0x%02x, not 0x%02x", v, hwmVendorITE)
		return m
	}
	for _, h := range Headers {
		lo, e1 := read(h.TachLo)
		hi, e2 := read(h.TachHi)
		if e1 != nil || e2 != nil {
			m.Error = "tach read failed"
			return m
		}
		f := FanReading{Header: h.N, RPM: RPMFromCount(int(hi)<<8 | int(lo)), Confirmed: h.Confirmed}
		if h.HasPWM {
			if d, err := read(h.Duty); err == nil {
				pct := int(d) * 100 / 255
				f.DutyPct = &pct
			}
			if c, err := read(h.Ctrl); err == nil {
				auto := c&AutoBit != 0
				f.Auto = &auto
			}
		} else {
			f.Note = "no PWM output known"
		}
		m.Fans = append(m.Fans, f)
	}
	for _, reg := range it8613Temps {
		b, err := read(reg)
		t := int(int8(b))
		if err != nil || b == 0x80 || t <= 0 || t > 125 {
			m.Temps = append(m.Temps, nil)
			continue
		}
		m.Temps = append(m.Temps, &t)
	}
	return m
}

// readMonitor is the one-shot read of the probe.
func readMonitor(io PortIO, sio uint16) Monitor {
	base, err := findBase(io, sio)
	if err != nil {
		return Monitor{Fans: []FanReading{}, Temps: []*int{}, Error: err.Error()}
	}
	return snapshot(func(reg byte) (byte, error) { return ecRead(io, base, reg) }, base)
}

// RPMFromCount: 0, 0xffff and 0x0fff mean no reading.
func RPMFromCount(count int) int {
	if count == 0 || count == 0xffff || count == 0x0fff {
		return 0
	}
	return 1350000 / (2 * count)
}

// Chip is an open IT8613E monitor for repeated reads and, for the fan test, writes. Every access takes an in-process
// mutex and the shared lock file, so the index/data port pair is never used by two parties at once.
type Chip struct {
	mu   sync.Mutex
	io   PortIO
	base uint16
	lock func() (func(), error)
}

// OpenChip checks that the Super-I/O is an IT8613E and finds its monitor. lock may be nil (tests).
func OpenChip(io PortIO, lock func() (func(), error)) (*Chip, error) {
	if lock == nil {
		lock = func() (func(), error) { return func() {}, nil }
	}
	c := &Chip{io: io, lock: lock}
	var base uint16
	err := c.locked(func() error {
		id, err := readSuperIOID(io, 0x2e)
		if err != nil {
			return err
		}
		if id != 0x8613 {
			return fmt.Errorf("Super-I/O chip id 0x%04x is not an IT8613E", id)
		}
		if base, err = findBase(io, 0x2e); err != nil {
			return err
		}
		v, err := ecRead(io, base, hwmVendorReg)
		if err != nil {
			return err
		}
		if v != hwmVendorITE {
			return fmt.Errorf("vendor register reads 0x%02x, not 0x%02x", v, hwmVendorITE)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	c.base = base
	return c, nil
}

func (c *Chip) locked(fn func() error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var unlock func()
	var err error
	for i := 0; i < lockTries; i++ { // up to about 2 s for another program to finish its access
		if unlock, err = c.lock(); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	defer unlock()
	return fn()
}

// Read reads one monitor register.
func (c *Chip) Read(reg byte) (v byte, err error) {
	err = c.locked(func() error { v, err = ecRead(c.io, c.base, reg); return err })
	return
}

// Write writes one monitor register. Only the fan test calls it.
func (c *Chip) Write(reg, val byte) error {
	return c.locked(func() error {
		if err := c.io.Out(c.base+5, reg); err != nil {
			return err
		}
		return c.io.Out(c.base+6, val)
	})
}

// Snapshot reads all headers and temperatures under one lock.
func (c *Chip) Snapshot() Monitor {
	var m Monitor
	if err := c.locked(func() error {
		m = snapshot(func(reg byte) (byte, error) { return ecRead(c.io, c.base, reg) }, c.base)
		return nil
	}); err != nil {
		return Monitor{Fans: []FanReading{}, Temps: []*int{}, Error: err.Error()}
	}
	return m
}
