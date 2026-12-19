package main

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/config"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
)

// powerErrors holds why the last attempt to set the power-on mode failed; empty when it did not.
type powerErrors struct {
	mu  sync.Mutex
	msg string
}

func (p *powerErrors) Get() string {
	if p == nil {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.msg
}

func (p *powerErrors) set(s string) {
	p.mu.Lock()
	p.msg = s
	p.mu.Unlock()
}

// keepPowerOn writes the wanted mode when the board holds another one, at start and then every 10 seconds, because the
// BIOS sets the board back at every start. With no wish in the config it touches nothing. It never writes a value
// it cannot decode and leaves the board as it is when the service stops: the mode is the setting the user chose.
func keepPowerOn(ctx context.Context, chip *sensors.Chip, store *config.Store, errs *powerErrors) {
	tick := func() {
		want := store.Get().PowerOn
		if want == "" {
			errs.set("")
			return
		}
		cur := chip.PowerOn()
		if cur.Error != "" || cur.Mode == want {
			errs.set(cur.Error)
			return
		}
		if err := chip.SetPowerOn(want); err != nil {
			errs.set(err.Error())
			log.Printf("power on after power loss: %v", err)
			return
		}
		errs.set("")
		log.Printf("power on after power loss: set to %s (was %s)", want, cur.Mode)
	}
	tick()
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			tick()
		}
	}
}
