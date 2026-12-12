// Package led drives the LED controller of UGREEN NAS devices (I2C address 0x3a). The frame format, op codes and timing
// follow the Unraid plugin's chip tool (MIT), which follows miskcoo/ugreen_leds_controller: one register per LED, a block
// write with a checksum, and the controller acknowledges with a 1 in register 0x80.
package led

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	cmdBrightness = 0x01
	cmdColor      = 0x02
	cmdOnOff      = 0x03
	cmdBlink      = 0x04
	cmdBreath     = 0x05

	regAck = 0x80

	// SMBus transfer types of the two frame shapes (Linux i2c-dev constants).
	smbusBlockData    = 5
	smbusI2CBlockData = 8

	retries      = 5
	ackReads     = 3
	minBlink     = 100
	minBreathOn  = 1000
	minBreathOff = 500
	maxPeriod    = 0x7fff
)

// Names of the LEDs in register order; the DXP2800 has power, netdev, disk1 and disk2.
var Names = []string{"power", "netdev", "disk1", "disk2", "disk3", "disk4", "disk5", "disk6", "disk7", "disk8"}

// IDOf is the register of a LED.
func IDOf(name string) (byte, error) {
	i := slices.Index(Names, name)
	if i < 0 {
		return 0, fmt.Errorf("unknown LED %q", name)
	}
	return byte(i), nil
}

// IO is one bus: the transfers a frame needs. Tests use a fake.
type IO interface {
	WriteBlock(command byte, size uint32, payload []byte) error
	ReadReg(command byte) (byte, error)
}

type frame struct {
	name  string
	size  uint32
	build func(id, command byte, params [4]byte) []byte
}

var (
	// frameLegacy is the DX/DXP frame: the ID is part of the payload, a big-endian checksum covers all but the ID.
	frameLegacy = frame{"legacy", smbusI2CBlockData, func(id, c byte, p [4]byte) []byte {
		pk := []byte{id, 0xa0, 0x01, 0x00, 0x00, c, p[0], p[1], p[2], p[3]}
		sum := 0
		for _, b := range pk[1:] {
			sum += int(b)
		}
		return append(pk, byte(sum>>8), byte(sum))
	}}
	// frameIdx is the SMBus block frame without the ID in the payload, checksum high byte first.
	frameIdx = frame{"idx", smbusBlockData, func(_, c byte, p [4]byte) []byte {
		pk := []byte{0xa0, 0x01, 0x00, 0x00, c, p[0], p[1], p[2], p[3]}
		sum := 0
		for _, b := range pk {
			sum += int(b)
		}
		return append(pk, byte(sum>>8), byte(sum))
	}}
)

// Controller sends commands over one bus. The DXP2800 has two frames: the order comes from the DMI system version,
// and the frame that was acknowledged last goes first from then on.
type Controller struct {
	io     IO
	mu     sync.Mutex
	frames []frame
	sleep  func(time.Duration)
}

// NewController builds a controller. idxFirst puts the idx frame first (DMI system version without "EM_").
func NewController(io IO, idxFirst bool) *Controller {
	f := []frame{frameLegacy, frameIdx}
	if idxFirst {
		f = []frame{frameIdx, frameLegacy}
	}
	return &Controller{io: io, frames: f, sleep: time.Sleep}
}

// IdxFirstFor follows miskcoo's rule for the DXP2800: "EM_" in the DMI system version means the legacy frame first, any other
// readable version the SMBus block frame; unreadable or placeholder versions keep the legacy frame first.
func IdxFirstFor(product, version string) bool {
	if product != "DXP2800" || version == "" || strings.Contains(version, "EM_") {
		return false
	}
	lower := strings.ToLower(version)
	for _, p := range []string{"default", "not specified", "to be filled", "system version", "none", "n/a"} {
		if strings.HasPrefix(lower, p) {
			return false
		}
	}
	return true
}

func (c *Controller) send(id, command byte, params [4]byte) error {
	var errs []error
	for i, f := range c.frames {
		err := c.sendFrame(f, id, command, params)
		if err == nil {
			if i > 0 { // remember the frame that worked
				c.frames[0], c.frames[i] = c.frames[i], c.frames[0]
			}
			return nil
		}
		errs = append(errs, fmt.Errorf("%s frame: %w", f.name, err))
	}
	return errors.Join(errs...)
}

// sendFrame waits for the acknowledgement (register 0x80 reads 1) before it retries the write.
func (c *Controller) sendFrame(f frame, id, command byte, params [4]byte) error {
	packet := f.build(id, command, params)
	err := errors.New("no attempt made")
	for i := 0; i < retries; i++ {
		if i == 0 {
			c.sleep(time.Millisecond)
		} else {
			c.sleep(30 * time.Millisecond)
		}
		if err = c.io.WriteBlock(id, f.size, packet); err != nil {
			continue
		}
		c.sleep(2 * time.Millisecond)
		for r := 0; r < ackReads; r++ {
			if r > 0 {
				c.sleep(5 * time.Millisecond)
			}
			var ok byte
			if ok, err = c.io.ReadReg(regAck); err == nil && ok == 1 {
				return nil
			}
			if err == nil {
				err = fmt.Errorf("the controller did not confirm the command (ack 0x%02x)", ok)
			}
		}
	}
	return err
}

// Look is how one LED should shine.
type Look struct {
	R, G, B     byte
	Brightness  byte   // 0..255
	Effect      string // static, breath, blink, off
	OnMs, OffMs int    // effect timing; 0 takes a default
}

func period(command byte, onMs, offMs int) [4]byte {
	minOn, minOff := minBlink, minBlink
	if command == cmdBreath {
		minOn, minOff = minBreathOn, minBreathOff
	}
	on := min(max(onMs, minOn), maxPeriod)
	off := min(max(offMs, minOff), maxPeriod)
	cycle := on + off
	return [4]byte{byte(cycle >> 8), byte(cycle), byte(on >> 8), byte(on)}
}

// Apply puts a look on one LED: colour, brightness, then the mode.
func (c *Controller) Apply(name string, l Look) error {
	id, err := IDOf(name)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if l.Effect == "off" {
		return c.send(id, cmdOnOff, [4]byte{0})
	}
	if err := c.send(id, cmdColor, [4]byte{l.R, l.G, l.B}); err != nil {
		return err
	}
	if err := c.send(id, cmdBrightness, [4]byte{l.Brightness}); err != nil {
		return err
	}
	switch l.Effect {
	case "breath":
		on, off := l.OnMs, l.OffMs
		if on == 0 {
			on, off = 1600, 1600
		}
		return c.send(id, cmdBreath, period(cmdBreath, on, off))
	case "blink":
		on, off := l.OnMs, l.OffMs
		if on == 0 {
			on, off = 500, 500
		}
		return c.send(id, cmdBlink, period(cmdBlink, on, off))
	default:
		return c.send(id, cmdOnOff, [4]byte{1})
	}
}
