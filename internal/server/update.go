package server

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/update"
)

// Updater is what the About page needs for the channel switch: the state, a fresh look at GitHub and the switch itself.
type Updater interface {
	State(ctx context.Context) update.State
	Refresh(ctx context.Context)
	Switch(ch update.Channel) error
}

func (o Options) updateHandlers(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/update", func(w http.ResponseWriter, r *http.Request) {
		if o.Updater == nil {
			write(w, http.StatusOK, update.State{})
			return
		}
		write(w, http.StatusOK, o.Updater.State(r.Context()))
	})
	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, r *http.Request) {
		if o.Updater == nil {
			write(w, http.StatusBadRequest, map[string]string{"error": "updates are not available for this installation"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		var q struct {
			Action  string `json:"action"`
			Channel string `json:"channel"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&q); err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		switch q.Action {
		case "check":
			o.Updater.Refresh(r.Context())
		case "switch":
			if q.Channel != string(update.Stable) && q.Channel != string(update.Next) {
				write(w, http.StatusBadRequest, map[string]string{"error": "channel must be stable or next"})
				return
			}
			if err := o.Updater.Switch(update.Channel(q.Channel)); err != nil {
				write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
		default:
			write(w, http.StatusBadRequest, map[string]string{"error": "action must be check or switch"})
			return
		}
		write(w, http.StatusOK, o.Updater.State(r.Context()))
	})
}

// DemoUpdater pretends: two invented releases and a switch with a download, a check, an installation and a restart that takes a
// few seconds and changes the version, so the page can be tried.
type DemoUpdater struct {
	state   *DemoState // the product the demo shows; nil: Proxmox Backup Server
	mu      sync.Mutex
	current string
	busy    string
	done    int64
	target  string
}

// NewDemoUpdater starts on the stable release 1.0.0.
func NewDemoUpdater() *DemoUpdater { return &DemoUpdater{current: "1.0.0"} }

// NewDemoUpdaterFor names the packages after the product the demo state shows.
func NewDemoUpdaterFor(s *DemoState) *DemoUpdater { return &DemoUpdater{current: "1.0.0", state: s} }

func (d *DemoUpdater) flavor() string {
	if d.state == nil {
		return "pbs"
	}
	_, p := d.state.Get()
	return p
}

const demoSize = 2910000

func (d *DemoUpdater) State(ctx context.Context) update.State {
	d.mu.Lock()
	defer d.mu.Unlock()
	t := time.Now().Add(-26 * time.Hour)
	fl := d.flavor()
	st := update.State{Enabled: true, Version: d.current, Channel: update.ChannelOf(d.current), Flavor: fl, Repo: "ugreen-nas-control/ugreen-nas-control-proxmox", Busy: d.busy, Done: d.done, Target: d.target, Checked: time.Now().Unix(),
		Stable: &update.Release{Channel: update.Stable, Version: "1.1.0", Tag: fl + "-v1.1.0", Name: "ugreen-nas-control-" + fl + "_1.1.0_amd64.deb", Published: t, Size: demoSize},
		Next:   &update.Release{Channel: update.Next, Version: "1.1.0+next.12", Tag: update.NextTag, Name: "ugreen-nas-control-" + fl + "_1.1.0+next.12_amd64.deb", Published: time.Now().Add(-2 * time.Hour), Size: demoSize}}
	if d.busy != "" {
		st.Total = demoSize
	}
	switch st.Channel {
	case update.Stable:
		st.UpdateOnThis = update.Compare(st.Stable.Version, d.current) > 0
	case update.Next:
		st.UpdateOnThis = update.Compare(st.Next.Version, d.current) > 0
	}
	return st
}

func (d *DemoUpdater) Refresh(ctx context.Context) {}

func (d *DemoUpdater) Switch(ch update.Channel) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.busy != "" {
		return context.DeadlineExceeded
	}
	target := "1.1.0"
	if ch == update.Next {
		target = "1.1.0+next.12"
	}
	d.busy, d.done, d.target = "downloading", 0, target
	go func() {
		for i := 1; i <= 8; i++ {
			time.Sleep(400 * time.Millisecond)
			d.mu.Lock()
			d.done = demoSize * int64(i) / 8
			d.mu.Unlock()
		}
		for _, st := range []string{"verifying", "installing", "restarting"} {
			d.mu.Lock()
			d.busy = st
			d.mu.Unlock()
			time.Sleep(1200 * time.Millisecond)
		}
		d.mu.Lock()
		d.busy, d.current, d.target = "", target, ""
		d.mu.Unlock()
	}()
	return nil
}
