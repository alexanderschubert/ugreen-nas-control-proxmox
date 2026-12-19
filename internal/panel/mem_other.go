//go:build !linux

package panel

import "errors"

// Mem is not available off Linux.
type Mem struct{}

func OpenMem() (*Mem, error)                 { return nil, errors.New("/dev/mem is only available on Linux") }
func (m *Mem) Read32(uint64) (uint32, error) { return 0, errors.New("not available") }
func (m *Mem) Close() error                  { return nil }
