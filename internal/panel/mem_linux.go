//go:build linux

package panel

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// Mem maps physical pages from /dev/mem read only, one page-aligned mapping per page. There is no write.
type Mem struct {
	f     *os.File
	pages map[uint64][]byte
}

// OpenMem opens /dev/mem read only. It needs root; a kernel with STRICT_DEVMEM may refuse ranges a driver has claimed.
func OpenMem() (*Mem, error) {
	f, err := os.OpenFile("/dev/mem", os.O_RDONLY|syscall.O_SYNC, 0)
	if err != nil {
		return nil, err
	}
	return &Mem{f: f, pages: map[uint64][]byte{}}, nil
}

// Read32 reads one aligned 32-bit word.
func (m *Mem) Read32(phys uint64) (uint32, error) {
	if phys&3 != 0 {
		return 0, fmt.Errorf("physical address 0x%X is not 4-byte aligned", phys)
	}
	ps := uint64(os.Getpagesize())
	base, off := phys&^(ps-1), int(phys&(ps-1))
	b, ok := m.pages[base]
	if !ok {
		var err error
		b, err = syscall.Mmap(int(m.f.Fd()), int64(base), int(ps), syscall.PROT_READ, syscall.MAP_SHARED)
		if err != nil {
			return 0, fmt.Errorf("map 0x%X: %w", base, err)
		}
		m.pages[base] = b
	}
	return *(*uint32)(unsafe.Pointer(&b[off])), nil //nolint:gosec // off is aligned and inside the mapped page
}

// Close unmaps and closes.
func (m *Mem) Close() error {
	for k, b := range m.pages {
		_ = syscall.Munmap(b)
		delete(m.pages, k)
	}
	return m.f.Close()
}
