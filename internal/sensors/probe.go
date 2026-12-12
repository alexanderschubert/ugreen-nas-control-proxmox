package sensors

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PortIO is what the Super-I/O probe needs; *hw.Ports implements it and tests use a fake.
type PortIO interface {
	In(port uint16) (byte, error)
	Out(port uint16, v byte) error
}

// LEDProbe is the read of the LED controller's chip identity at 0x3a, the same check the Unraid plugin makes before it writes.
type LEDProbe struct {
	Bus    string `json:"bus,omitempty"`
	Addr   string `json:"addr"`
	ChipID string `json:"chip_id,omitempty"`
	Match  bool   `json:"match"`
	Error  string `json:"error,omitempty"`
}

// SuperIOProbe is the chip ID read from the Super-I/O chip (IT8613E reads 0x8613).
type SuperIOProbe struct {
	Checked bool   `json:"checked"`
	Port    string `json:"port,omitempty"`
	ChipID  string `json:"chip_id,omitempty"`
	Chip    string `json:"chip,omitempty"`
	Error   string `json:"error,omitempty"`
	// Monitor is the hardware monitor of an IT8613E: fan speeds, duty values and temperatures.
	Monitor *Monitor `json:"monitor,omitempty"`
}

// Probe is both results.
type Probe struct {
	LED     LEDProbe     `json:"led"`
	SuperIO SuperIOProbe `json:"superio"`
}

const (
	ledAddr   = 0x3a
	ledIDReg  = 0x5a
	ledIDWant = 0xc5b2
)

// ProbeLED finds the SMBus I801 adapter by name and reads the chip identity. Read only.
func (r Reader) ProbeLED() LEDProbe {
	p := LEDProbe{Addr: fmt.Sprintf("0x%02x", ledAddr)}
	dirs, _ := filepath.Glob(filepath.Join(r.Sys, "class/i2c-dev/i2c-*"))
	for _, d := range dirs {
		if strings.Contains(read(filepath.Join(d, "name")), "SMBus I801") {
			p.Bus = filepath.Base(d)
			break
		}
	}
	if p.Bus == "" {
		p.Error = "no SMBus I801 adapter found"
		return p
	}
	if r.ReadWord == nil {
		p.Error = "SMBus access not available"
		return p
	}
	v, err := r.ReadWord(filepath.Join(r.Dev, p.Bus), ledAddr, ledIDReg)
	if err != nil {
		p.Error = err.Error()
		return p
	}
	p.ChipID = fmt.Sprintf("0x%04x", v)
	p.Match = v == ledIDWant
	return p
}

var superIOChips = map[uint16]string{0x8613: "IT8613E", 0x8620: "IT8620E", 0x8628: "IT8628E", 0x8625: "IT8625E"}

// ProbeSuperIO reads the Super-I/O chip ID. It enters the chip's configuration mode with the usual key,
// reads the two ID registers and leaves it again; no setting is changed. Only runs when asked for.
func (r Reader) ProbeSuperIO(io PortIO) SuperIOProbe {
	p := SuperIOProbe{Checked: true}
	if io == nil {
		p.Error = "port access not available"
		return p
	}
	for _, base := range []uint16{0x2e, 0x4e} {
		id, err := readSuperIOID(io, base)
		if err != nil {
			p.Error = err.Error()
			return p
		}
		if id == 0 || id == 0xffff {
			continue
		}
		p.Port, p.ChipID, p.Error = fmt.Sprintf("0x%02x", base), fmt.Sprintf("0x%04x", id), ""
		p.Chip = superIOChips[id]
		if id == 0x8613 {
			m := readMonitor(io, base)
			p.Monitor = &m
		}
		return p
	}
	p.Error = "no Super-I/O chip answered on 0x2e or 0x4e"
	return p
}

func readSuperIOID(io PortIO, base uint16) (uint16, error) {
	data := base + 1
	key := byte(0x55)
	if base == 0x4e {
		key = 0xaa
	}
	for _, v := range []byte{0x87, 0x01, 0x55, key} {
		if err := io.Out(base, v); err != nil {
			return 0, err
		}
	}
	// Always leave configuration mode again: register 0x02, value 0x02.
	defer func() { io.Out(base, 0x02); io.Out(data, 0x02) }()
	var id uint16
	for i, reg := range []byte{0x20, 0x21} {
		if err := io.Out(base, reg); err != nil {
			return 0, err
		}
		b, err := io.In(data)
		if err != nil {
			return 0, err
		}
		id |= uint16(b) << (8 * (1 - i))
	}
	return id, nil
}

// Exists reports whether a path exists; used by main for friendly messages.
func Exists(p string) bool { _, err := os.Stat(p); return err == nil }

// RetryLED asks the LED controller again while it does not give its identity: right after a restart of the service, or while the
// controller still works on the last frame, a read can come back as 0x0000 or fail, and the LED control would stay off until the next
// restart. It returns the first probe that matches, or the last one after tries attempts.
func RetryLED(first LEDProbe, probe func() LEDProbe, sleep func(time.Duration), every time.Duration, tries int, logf func(string, ...any)) LEDProbe {
	p := first
	for i := 0; i < tries && !p.Match && p.Bus != ""; i++ {
		logf("LED controller did not answer with its identity (%s %s), asking again", p.ChipID, p.Error)
		sleep(every)
		p = probe()
	}
	return p
}
