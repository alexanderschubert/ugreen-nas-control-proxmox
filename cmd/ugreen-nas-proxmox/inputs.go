package main

import (
	"context"
	"sync"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
)

// diskCache keeps the last disk list. Asking smartctl for every disk on each page poll is slow and, for a drive that is
// asleep, a needless call; the list is refreshed in the background (-n standby never wakes a drive).
type diskCache struct {
	r    sensors.Reader
	mu   sync.Mutex
	list []sensors.Disk
	ok   bool
}

func (d *diskCache) refresh() {
	l := d.r.Disks()
	d.mu.Lock()
	d.list, d.ok = l, true
	d.mu.Unlock()
}

// Start refreshes every interval until ctx ends.
func (d *diskCache) Start(ctx context.Context, every time.Duration) {
	d.refresh()
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				d.refresh()
			}
		}
	}()
}

// Get returns the cached list.
func (d *diskCache) Get() []sensors.Disk {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]sensors.Disk(nil), d.list...)
}

// liveInputs are the temperatures the controller follows.
type liveInputs struct {
	r     sensors.Reader
	disks *diskCache
	skip  func() ([]string, int) // drives the settings leave out, and the NVMe offset
}

func (l liveInputs) CPU() *float64 { return l.r.CPUTemp() }

func (l liveInputs) DiskMax() *float64 {
	var skip []string
	var off int
	if l.skip != nil {
		skip, off = l.skip()
	}
	return sensors.HottestDisk(l.disks.Get(), skip, off)
}
