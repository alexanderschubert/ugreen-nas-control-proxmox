//go:build !linux

package led

import "errors"

// Bus exists on Linux only.
type Bus struct{}

func OpenBus(dev string, addr uintptr) (*Bus, error) {
	return nil, errors.New("only available on Linux")
}
func (b *Bus) Close() error { return nil }
func (b *Bus) WriteBlock(command byte, size uint32, payload []byte) error {
	return errors.New("only available on Linux")
}
func (b *Bus) ReadReg(command byte) (byte, error) { return 0, errors.New("only available on Linux") }
