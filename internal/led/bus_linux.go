//go:build linux

package led

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	ioctlSlave = 0x0703
	ioctlSMBus = 0x0720
	smbusWrite = 0
	smbusRead  = 1
	smbusByteD = 2
	blockMax   = 32
)

type smbusIoctlData struct {
	readWrite uint8
	command   uint8
	size      uint32
	data      *[blockMax + 2]byte
}

// Bus is an open /dev/i2c-N with the controller's address selected.
type Bus struct{ f *os.File }

// OpenBus opens the device and selects address addr.
func OpenBus(dev string, addr uintptr) (*Bus, error) {
	f, err := os.OpenFile(dev, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), ioctlSlave, addr); e != 0 {
		f.Close()
		return nil, fmt.Errorf("select address 0x%02x: %w", addr, e)
	}
	return &Bus{f}, nil
}

func (b *Bus) Close() error { return b.f.Close() }

func (b *Bus) smbus(rw, command byte, size uint32, data *[blockMax + 2]byte) error {
	a := smbusIoctlData{readWrite: rw, command: command, size: size, data: data}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, b.f.Fd(), ioctlSMBus, uintptr(unsafe.Pointer(&a))); e != 0 {
		return e
	}
	return nil
}

// WriteBlock writes a block of the given SMBus transfer type to register command.
func (b *Bus) WriteBlock(command byte, size uint32, payload []byte) error {
	var d [blockMax + 2]byte
	d[0] = byte(len(payload))
	copy(d[1:], payload)
	return b.smbus(smbusWrite, command, size, &d)
}

// ReadByte reads a byte from register command.
func (b *Bus) ReadReg(command byte) (byte, error) {
	var d [blockMax + 2]byte
	if err := b.smbus(smbusRead, command, smbusByteD, &d); err != nil {
		return 0, err
	}
	return d[0], nil
}
