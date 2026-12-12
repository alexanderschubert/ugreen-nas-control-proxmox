//go:build linux

// Package hw holds the three low-level reads of the prototype: an SMBus word, a Super-I/O port and a lock file.
package hw

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	i2cSlave      = 0x0703
	i2cSmbus      = 0x0720
	smbusRead     = 1
	smbusWordData = 3
)

type smbusArgs struct {
	readWrite uint8
	command   uint8
	size      uint32
	data      *[34]byte
}

func ioctl(fd uintptr, req, arg uintptr) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg); e != 0 {
		return e
	}
	return nil
}

// SMBusReadWord reads one word (read word data) from addr on the bus device, for example /dev/i2c-0.
// It only reads. A device that is claimed by a kernel driver gives EBUSY.
func SMBusReadWord(dev string, addr, cmd uint8) (uint16, error) {
	f, err := os.OpenFile(dev, os.O_RDWR, 0)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	if err := ioctl(f.Fd(), i2cSlave, uintptr(addr)); err != nil {
		return 0, fmt.Errorf("select address 0x%02x: %w", addr, err)
	}
	var d [34]byte
	a := smbusArgs{readWrite: smbusRead, command: cmd, size: smbusWordData, data: &d}
	if err := ioctl(f.Fd(), i2cSmbus, uintptr(unsafe.Pointer(&a))); err != nil {
		return 0, fmt.Errorf("read 0x%02x: %w", cmd, err)
	}
	return uint16(d[0]) | uint16(d[1])<<8, nil
}

// Ports is /dev/port: byte reads and writes at an I/O port.
type Ports struct{ f *os.File }

// OpenPorts opens /dev/port (or another path for tests).
func OpenPorts(path string) (*Ports, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return &Ports{f}, nil
}

func (p *Ports) Close() error { return p.f.Close() }

func (p *Ports) In(port uint16) (byte, error) {
	var b [1]byte
	_, err := p.f.ReadAt(b[:], int64(port))
	return b[0], err
}

func (p *Ports) Out(port uint16, v byte) error {
	_, err := p.f.WriteAt([]byte{v}, int64(port))
	return err
}

// Lock takes an exclusive lock file so two programs never use the Super-I/O index port at once.
func Lock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("another program holds %s: %w", path, err)
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}
