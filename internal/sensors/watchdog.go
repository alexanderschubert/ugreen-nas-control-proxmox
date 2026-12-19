package sensors

import (
	"fmt"
	"os"
)

// Watchdog is the state of the IT8613E hardware watchdog (logical device 7), read only. Nothing here writes a
// register: a non-zero write to the value registers would also start a stopped timer.
type Watchdog struct {
	// State: off (value 0), armed (the BIOS timer runs and resets the box when nobody feeds it), not_counting (a
	// stale non-zero value of a timer the BIOS switched off), yielded (the kernel module it87_wdt owns the chip).
	State   string `json:"state"`
	Unit    string `json:"unit,omitempty"`  // seconds or minutes
	Value   int    `json:"value"`           // the 16-bit value register
	Seconds int    `json:"seconds"`         // the same in seconds
	Raw     string `json:"raw,omitempty"`   // 0x71 to 0x74 as read, for reports
	Error   string `json:"error,omitempty"` // why nothing could be read
}

const (
	ldnWatchdog = 0x07

	wdtCtrlReg = 0x71
	wdtCfgReg  = 0x72
	wdtLoReg   = 0x73
	wdtHiReg   = 0x74

	wdtSecondsBit = 0x80 // 0x72: the unit is seconds, clear = minutes
	wdtTOVEBit    = 0x20 // 0x72 bit 5
	wdtCtrlBit0   = 0x01 // 0x71 bit 0
)

// DecodeWatchdog turns the four registers into a state. The armed rule rests on two readings of a DXP6800 Pro in the
// Unraid plugin: BIOS watchdog on 0x71=00 0x72=80 0x73=b4, off 0x71=01 0x72=20 0x73=38 (stale value).
func DecodeWatchdog(ctrl, cfg, lo, hi byte) Watchdog {
	w := Watchdog{Value: int(hi)<<8 | int(lo), Unit: "minutes"}
	if cfg&wdtSecondsBit != 0 {
		w.Unit = "seconds"
	}
	w.Seconds = w.Value
	if w.Unit == "minutes" {
		w.Seconds *= 60
	}
	w.Raw = fmt.Sprintf("0x71=%02x 0x72=%02x 0x73=%02x 0x74=%02x", ctrl, cfg, lo, hi)
	switch {
	case w.Value == 0:
		w.State = "off"
	case ctrl&wdtCtrlBit0 == 0 && cfg&wdtTOVEBit == 0:
		w.State = "armed"
	default:
		w.State = "not_counting"
	}
	return w
}

// Watchdog reads the watchdog registers under the hardware lock. While the kernel's it87_wdt is loaded it touches
// nothing and reports yielded.
func (c *Chip) Watchdog() Watchdog {
	if _, err := os.Stat("/sys/module/it87_wdt"); err == nil {
		return Watchdog{State: "yielded"}
	}
	var w Watchdog
	err := c.locked(func() error {
		var err error
		w, err = readWatchdog(c.io)
		return err
	})
	if err != nil {
		return Watchdog{State: "unavailable", Error: err.Error()}
	}
	return w
}

func readWatchdog(io PortIO) (Watchdog, error) {
	r, err := readSIO(io, ldnWatchdog, wdtCtrlReg, wdtCfgReg, wdtLoReg, wdtHiReg)
	if err != nil {
		return Watchdog{}, err
	}
	return DecodeWatchdog(r[0], r[1], r[2], r[3]), nil
}
