// Package server serves the JSON API and the embedded web page.
package server

import (
	"encoding/json"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/config"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/control"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/curve"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/history"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/led"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/mqtt"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/panel"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
)

// Source is where the numbers come from: the real machine or the demo.
type Source interface {
	Model() string
	CPUTemp() *float64
	Fans() []sensors.Fan
	Disks() []sensors.Disk
	LEDs() sensors.LEDs
	Probe() sensors.Probe
	// Monitor is the live IT8613E monitor, nil when the service runs without -monitor.
	Monitor() *sensors.Monitor
	// Control is the state of the fan controller, nil where fan control is not available on this device.
	Control() *control.Status
	// LED is the state of the LED manager, nil where LED control is not available on this device.
	LED() *led.Status
	// Identify makes the LED of a bay blink for a while (on) or stops it (off).
	Identify(led string, on bool) error
	// ShutdownTest shows the shutdown signal on the power LED for a few seconds.
	ShutdownTest() error
	// Hardware is what the case drawings show.
	Hardware() *sensors.Hardware
	// Platform is "pbs", "pve", "proxmox" or "".
	Platform() string
	// Info is the operating system, kernel, BIOS and the version of the Proxmox product.
	Info() sensors.SysInfo
}

// Status is the answer of GET /api/status.
type Status struct {
	Time     string            `json:"time"`
	Demo     bool              `json:"demo"`
	Model    string            `json:"model"`
	Platform string            `json:"platform"`
	CPUC     *float64          `json:"cpu_c"`
	Disks    []sensors.Disk    `json:"disks"`
	Fans     []sensors.Fan     `json:"fans"`
	LEDs     sensors.LEDs      `json:"leds"`
	Probe    sensors.Probe     `json:"probe"`
	Monitor  *sensors.Monitor  `json:"monitor,omitempty"`
	Watchdog *sensors.Watchdog `json:"watchdog,omitempty"`
	PowerOn  *sensors.PowerOn  `json:"power_on,omitempty"`
	Panel    *panel.Buttons    `json:"panel,omitempty"`
	Control  *control.Status   `json:"control,omitempty"`
	LEDState *led.Status       `json:"led,omitempty"`
	Hardware *sensors.Hardware `json:"hardware,omitempty"`
	Config   config.Config     `json:"config"`
	Fan      FanDecision       `json:"fan"`
	Info     sensors.SysInfo   `json:"info"`
	Version  string            `json:"version,omitempty"`
	MQTT     *mqtt.Status      `json:"mqtt,omitempty"` // what the publisher does, where there is one
}

// FanDecision is what the controller would set. Applied stays false: the prototype writes no fan chip.
type FanDecision struct {
	Mode      string   `json:"mode"`
	TargetPct *float64 `json:"target_pct"`
	Emergency bool     `json:"emergency"`
	Reason    string   `json:"reason"`
	Applied   bool     `json:"applied"`
}

// Options of the handler beyond the source and the settings.
type Options struct {
	Demo         bool
	DemoState    *DemoState      // with Demo: the model and product the page can choose
	MQTT         *mqtt.Publisher // nil: no publisher in this run (the demo)
	AllowedHosts []string
	Version      string // of this service, for the About page
	Auth         *Auth  // nil: no login, for loopback use
	History      *history.Recorder
	Updater      Updater // nil: no channel switch for this installation
	// Notify sends a message to Proxmox (a mail to root); nil: not available.
	Notify func(subject, body string) error
}

// Handler builds the routes. static is the web page (index.html at its root).
func Handler(src Source, store *config.Store, static fs.FS, o Options) http.Handler {
	demo, allowedHosts := o.Demo, o.AllowedHosts
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		st := snapshot(src, store.Get(), demo)
		st.Version = o.Version
		if o.MQTT != nil {
			ms := o.MQTT.Status()
			st.MQTT = &ms
		}
		write(w, http.StatusOK, st)
	})
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, store.Get().Public())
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
		if c.Control && src.Control() == nil {
			write(w, http.StatusBadRequest, map[string]string{"error": "fan control is not available on this device"})
			return
		}
		if c.LED.Enabled && src.LED() == nil {
			write(w, http.StatusBadRequest, map[string]string{"error": "LED control is not available on this device"})
			return
		}
		if err := store.Set(c.KeepSecrets(store.Get())); err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		write(w, http.StatusOK, store.Get().Public())
	})
	mux.HandleFunc("POST /api/fan-profile/check", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		p, err := config.ParseProfile(r.Body)
		if err == nil {
			_, err = p.Apply(store.Get()) // the same checks as a save; nothing is stored
		}
		if err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		write(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/mqtt/test", func(w http.ResponseWriter, r *http.Request) {
		if o.Demo {
			write(w, http.StatusBadRequest, map[string]string{"error": "In der Demo gibt es keinen Broker zum Testen."})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
		var m config.MQTT
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&m); err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if m.Pass == "" {
			m.Pass = store.Get().MQTT.Pass // a test with the form, the stored password where none was typed
		}
		if err := m.Settings().Check(); err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := mqtt.Test(m.Settings()); err != nil {
			write(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		write(w, http.StatusOK, map[string]bool{"ok": true})
	})
	if o.Demo && o.DemoState != nil {
		o.DemoState.routes(mux)
	}
	mux.HandleFunc("GET /api/history", o.historyHandler())
	o.updateHandlers(mux)
	mux.HandleFunc("POST /api/led/identify", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		var q struct {
			LED string `json:"led"`
			On  bool   `json:"on"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&q); err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := src.Identify(q.LED, q.On); err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		write(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/led/shutdown-test", func(w http.ResponseWriter, r *http.Request) {
		if err := src.ShutdownTest(); err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		write(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/notify/test", func(w http.ResponseWriter, r *http.Request) {
		if o.Notify == nil {
			write(w, http.StatusBadRequest, map[string]string{"error": "Meldungen an Proxmox sind hier nicht verfügbar"})
			return
		}
		if err := o.Notify("Testnachricht", "Das ist eine Testnachricht. Wenn du sie liest, kommen Meldungen von UGREEN NAS Control in Proxmox an."); err != nil {
			write(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		write(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.Handle("GET /", http.FileServerFS(static))
	var h http.Handler = mux
	if o.Auth != nil {
		h = o.Auth.middleware(h)
	}
	return guard(noStore(h), allowedHosts, o.Auth != nil)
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
	return Status{Time: time.Now().Format(time.RFC3339), Demo: demo, Model: src.Model(), Platform: src.Platform(), CPUC: cpu, Disks: disks,
		Fans: src.Fans(), LEDs: src.LEDs(), Probe: src.Probe(), Monitor: src.Monitor(), Watchdog: watchdogOf(src), PowerOn: powerOnOf(src), Panel: panelOf(src), Control: src.Control(), LEDState: src.LED(), Hardware: src.Hardware(), Config: c.Public(), Fan: fd, Info: src.Info()}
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

// guard keeps other websites and other hosts away from a page that can change settings: the Host header must be
// a loopback name (or one given with -allow-host), which stops DNS rebinding, and a POST must be application/json,
// which a web page of another origin cannot send without a preflight this server never answers.
func guard(h http.Handler, extra []string, behindProxmox bool) http.Handler {
	ok := map[string]bool{"127.0.0.1": true, "localhost": true, "::1": true}
	for _, e := range extra {
		ok[strings.ToLower(e)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if hh, _, err := net.SplitHostPort(r.Host); err == nil {
			host = hh
		}
		host = strings.Trim(strings.ToLower(host), "[]")
		if behindProxmox {
			// The Proxmox login protects the page; it may be opened by the host's own name. Only the Proxmox web interface of the
			// same host may frame it.
			w.Header().Set("Content-Security-Policy", "frame-ancestors https://"+host+":8007 https://"+host+":8006")
		} else if !ok[host] {
			http.Error(w, "host not allowed (start with -allow-host "+host+")", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost {
			if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
				http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

// watchdogOf asks the source for the watchdog state, where it can read one (the real machine with -monitor, the demo).
func watchdogOf(src Source) *sensors.Watchdog {
	if w, ok := src.(interface{ Watchdog() *sensors.Watchdog }); ok {
		return w.Watchdog()
	}
	return nil
}

// powerOnOf is the same for the power-on setting.
func powerOnOf(src Source) *sensors.PowerOn {
	if w, ok := src.(interface{ PowerOn() *sensors.PowerOn }); ok {
		return w.PowerOn()
	}
	return nil
}

// panelOf is the same for the front-panel buttons.
func panelOf(src Source) *panel.Buttons {
	if w, ok := src.(interface{ Panel() *panel.Buttons }); ok {
		return w.Panel()
	}
	return nil
}
