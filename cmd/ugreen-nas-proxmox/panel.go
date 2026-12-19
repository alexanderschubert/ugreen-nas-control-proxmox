package main

import (
	"sync"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/panel"
)

// panelCache reads the front-panel buttons through /dev/mem (read only) at most every 2 seconds. It opens the device
// per read and closes it again, so nothing stays mapped.
type panelCache struct {
	spec *panel.ButtonSpec
	mu   sync.Mutex
	at   time.Time
	last panel.Buttons
}

func (c *panelCache) Get() *panel.Buttons {
	if c == nil || c.spec == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.at) < 2*time.Second {
		b := c.last
		return &b
	}
	c.at = time.Now()
	m, err := panel.OpenMem()
	if err != nil {
		c.last = panel.Buttons{Error: err.Error()}
	} else {
		c.last = c.spec.Read(m)
		m.Close()
	}
	b := c.last
	return &b
}
