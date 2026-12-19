package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/jobs"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/zfs"
)

// runTool runs a program with a time limit and gives its output. A program that is not installed (zpool on a box without ZFS) is an error.
func runTool(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output()
}

// poolJobCache keeps the last answer about the ZFS pools and the Proxmox tasks for the LEDs. Both calls are slow enough that they run in
// the background, every 30 seconds, and never while a LED tick waits for them.
type poolJobCache struct {
	platform string
	run      zfs.Runner
	mu       sync.Mutex
	pools    map[string]string
	state    jobs.State
}

func (c *poolJobCache) refresh() {
	pools := zfs.Status(zfs.Runner(c.run))
	host, _ := os.Hostname()
	if i := strings.IndexByte(host, '.'); i >= 0 {
		host = host[:i]
	}
	st, ok := jobs.Read(jobs.Runner(c.run), c.platform, host, time.Now())
	c.mu.Lock()
	c.pools = pools
	if ok {
		c.state = st
	} else {
		c.state = jobs.State{} // a list that cannot be read shows nothing, not the last guess
	}
	c.mu.Unlock()
}

// Start refreshes now and then every interval until ctx ends.
func (c *poolJobCache) Start(ctx context.Context, every time.Duration) {
	c.refresh()
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				c.refresh()
			}
		}
	}()
}

// Pool is the ZFS state of a drive by device name ("sda"): "", "scrub", "resilver" or "fault".
func (c *poolJobCache) Pool(dev string) string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pools[dev]
}

// Jobs is the state of the Proxmox tasks.
func (c *poolJobCache) Jobs() jobs.State {
	if c == nil {
		return jobs.State{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}
