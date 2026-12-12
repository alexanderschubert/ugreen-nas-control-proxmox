// Package server serves the JSON API and the embedded web page.
package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"time"

	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/config"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/curve"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/sensors"
)

// Source is where the numbers come from: the real machine or the demo.
type Source interface {
	Model() string
	CPUTemp() *float64
	Fans() []sensors.Fan
	Disks() []sensors.Disk
	LEDs() sensors.LEDs
	Probe() sensors.Probe
}

// Status is the answer of GET /api/status.
type Status struct {
	Time   string         `json:"time"`
	Demo   bool           `json:"demo"`
	Model  string         `json:"model"`
	CPUC   *float64       `json:"cpu_c"`
	Disks  []sensors.Disk `json:"disks"`
	Fans   []sensors.Fan  `json:"fans"`
	LEDs   sensors.LEDs   `json:"leds"`
	Probe  sensors.Probe  `json:"probe"`
	Config config.Config  `json:"config"`
	Fan    FanDecision    `json:"fan"`
}

// FanDecision is what the controller would set. Applied stays false: the prototype writes no fan chip.
type FanDecision struct {
	Mode      string   `json:"mode"`
	TargetPct *float64 `json:"target_pct"`
	Emergency bool     `json:"emergency"`
	Reason    string   `json:"reason"`
	Applied   bool     `json:"applied"`
}

// Handler builds the routes. static is the web page (index.html at its root).
func Handler(src Source, store *config.Store, demo bool, static fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, snapshot(src, store.Get(), demo))
	})
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, store.Get())
	})
	mux.HandleFunc("POST /api/config", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		var c config.Config
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&c); err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := store.Set(c); err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		write(w, http.StatusOK, store.Get())
	})
	mux.Handle("GET /", http.FileServerFS(static))
	return noStore(mux)
}

func snapshot(src Source, c config.Config, demo bool) Status {
	cpu := src.CPUTemp()
	disks := src.Disks()
	var hot *float64
	for _, d := range disks {
		if d.TempC != nil && (hot == nil || *d.TempC > *hot) {
			t := *d.TempC
			hot = &t
		}
	}
	fd := FanDecision{Mode: c.Mode}
	if pts := c.Curve(); pts != nil {
		d := curve.Target(pts, curve.Input{CPU: cpu, DiskMax: hot}, c.Limits, c.MinPct)
		fd.TargetPct, fd.Emergency, fd.Reason = &d.Pct, d.Emergency, d.Reason
	} else {
		fd.Reason = "BIOS mode: the plugin does not regulate"
	}
	return Status{Time: time.Now().Format(time.RFC3339), Demo: demo, Model: src.Model(), CPUC: cpu, Disks: disks,
		Fans: src.Fans(), LEDs: src.LEDs(), Probe: src.Probe(), Config: c, Fan: fd}
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func noStore(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		h.ServeHTTP(w, r)
	})
}
