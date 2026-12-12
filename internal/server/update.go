package server

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/update"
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

// DemoUpdater pretends: two invented releases and a switch that takes a few seconds and changes the version, so the page can be tried.
type DemoUpdater struct {
	mu      sync.Mutex
	current string
	busy    string
}

// NewDemoUpdater starts on the stable release 1.0.0.
func NewDemoUpdater() *DemoUpdater { return &DemoUpdater{current: "1.0.0"} }

func (d *DemoUpdater) State(ctx context.Context) update.State {
	d.mu.Lock()
	defer d.mu.Unlock()
	t := time.Now().Add(-26 * time.Hour)
	st := update.State{Enabled: true, Version: d.current, Channel: update.ChannelOf(d.current), Flavor: "pbs", Repo: "alexanderschubert/ugreen-nas-control-proxmox", Busy: d.busy, Checked: time.Now().Unix(),
		Stable: &update.Release{Channel: update.Stable, Version: "1.1.0", Tag: "pbs-v1.1.0", Name: "ugreen-nas-control-pbs_1.1.0_amd64.deb", Published: t, Size: 2900000},
		Next:   &update.Release{Channel: update.Next, Version: "1.1.0+next.12", Tag: "next", Name: "ugreen-nas-control-pbs_1.1.0+next.12_amd64.deb", Published: time.Now().Add(-2 * time.Hour), Size: 2910000}}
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
	d.busy = "downloading"
	go func() {
		time.Sleep(2 * time.Second)
		d.mu.Lock()
		d.busy = "installing"
		d.mu.Unlock()
		time.Sleep(2 * time.Second)
		d.mu.Lock()
		d.busy = ""
		if ch == update.Next {
			d.current = "1.1.0+next.12"
		} else {
			d.current = "1.1.0"
		}
		d.mu.Unlock()
	}()
	return nil
}
