package led

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Bay is what the status mode needs of one drive bay.
type Bay struct {
	Present bool
	TempC   *float64
	Standby bool
}

// Inputs are the facts the status mode follows.
type Inputs interface {
	Bays() []Bay // index 0 is bay 1
	NetLink() *bool
	Now() time.Time
}

// ManualLook is the setting of one LED in manual mode.
type ManualLook struct {
	Color  string `json:"color"`  // #rrggbb
	Effect string `json:"effect"` // static, breath, blink, off
}

// Night dims the LEDs in a time window; Brightness 0 switches them off.
type Night struct {
	Enabled    bool `json:"enabled"`
	From       int  `json:"from"` // hour 0..23
	To         int  `json:"to"`
	Brightness int  `json:"brightness"` // percent 0..100
}

// Settings are what the page sets, read before every tick.
type Settings struct {
	Enabled    bool
	Mode       string // status or manual
	Brightness int    // percent 1..100
	Manual     map[string]ManualLook
	Night      Night
	WarmC      float64 // a bay at or above this temperature shows amber
	HotC       float64 // red
}

// Status is what the page shows.
type Status struct {
	Enabled bool              `json:"enabled"`
	Mode    string            `json:"mode"`
	Night   bool              `json:"night"`
	Looks   map[string]string `json:"looks"` // LED name to "#rrggbb effect"
	Error   string            `json:"error,omitempty"`
}

// Manager decides what each LED shows and writes only what changed. When the switch is off it writes nothing: the LEDs
// keep their last state, as in the Unraid plugin.
type Manager struct {
	mu    sync.Mutex
	ctl   *Controller
	names []string
	last  map[string]Look
	st    Status
	lock  func() (func(), error)
}

// NewManager builds a manager for the LEDs names (power, netdev, disk1, ...). lock may be nil.
func NewManager(ctl *Controller, names []string, lock func() (func(), error)) *Manager {
	if lock == nil {
		lock = func() (func(), error) { return func() {}, nil }
	}
	return &Manager{ctl: ctl, names: names, last: map[string]Look{}, lock: lock, st: Status{Looks: map[string]string{}}}
}

// Status is a copy of the last tick.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.st
	st.Looks = map[string]string{}
	for k, v := range m.st.Looks {
		st.Looks[k] = v
	}
	return st
}

func hex(c string) (r, g, b byte) {
	if len(c) == 7 && c[0] == '#' {
		if v, err := strconv.ParseUint(c[1:], 16, 32); err == nil {
			return byte(v >> 16), byte(v >> 8), byte(v)
		}
	}
	return 255, 255, 255
}

func inNight(n Night, now time.Time) bool {
	if !n.Enabled || n.From == n.To {
		return false
	}
	h := now.Hour()
	if n.From < n.To {
		return h >= n.From && h < n.To
	}
	return h >= n.From || h < n.To
}

func scale(pct int) byte { return byte(min(max(pct, 0), 100) * 255 / 100) }

// Looks computes what every LED should show. Exported for tests and the page.
func Looks(names []string, s Settings, in Inputs) (map[string]Look, bool) {
	night := inNight(s.Night, in.Now())
	pct := s.Brightness
	if night {
		pct = s.Night.Brightness
	}
	out := map[string]Look{}
	bays := in.Bays()
	for _, n := range names {
		var l Look
		if s.Mode == "manual" {
			ml := s.Manual[n]
			r, g, b := hex(ml.Color)
			l = Look{R: r, G: g, B: b, Effect: ml.Effect}
			if l.Effect == "" {
				l.Effect = "static"
			}
			l.Brightness = scale(pct)
		} else {
			l = statusLook(n, s, in, bays)
			l.Brightness = scale(pct * int(l.Brightness) / 255)
		}
		if pct == 0 {
			l.Effect = "off"
		}
		out[n] = l
	}
	return out, night
}

// own is the colour the user chose for an LED (the manual setting), or the default when none is valid. In status mode it is the
// colour of the normal state: power, a network link that is up, a bay that is fine. Warnings keep their own colours.
func own(s Settings, name string, r, g, b byte) (byte, byte, byte) {
	if c := s.Manual[name].Color; len(c) == 7 && c[0] == '#' {
		if v, err := strconv.ParseUint(c[1:], 16, 32); err == nil {
			return byte(v >> 16), byte(v >> 8), byte(v)
		}
	}
	return r, g, b
}

// statusLook: power white, network blue with a link and red without, bays green, amber when warm, red when hot, dim in
// standby and off when empty. The colours of the normal states are the ones set for the LED, the effect only counts for the power LED.
// Brightness 255 here means "the configured brightness"; standby is dimmed to a sixth.
func statusLook(name string, s Settings, in Inputs, bays []Bay) Look {
	full := Look{Effect: "static", Brightness: 255}
	switch {
	case name == "power":
		full.R, full.G, full.B = own(s, name, 255, 255, 255)
		switch e := s.Manual[name].Effect; e {
		case "breath", "blink", "off":
			full.Effect = e
		}
		return full
	case name == "netdev":
		switch l := in.NetLink(); {
		case l == nil:
			full.R, full.G, full.B = 255, 255, 255
			full.Brightness = 40
		case *l:
			full.R, full.G, full.B = own(s, name, 0x2f, 0x7f, 0xd1)
		default:
			full.R, full.G, full.B = 0xd9, 0x35, 0x2b
		}
		return full
	case strings.HasPrefix(name, "disk"):
		n, err := strconv.Atoi(strings.TrimPrefix(name, "disk"))
		if err != nil || n < 1 || n > len(bays) || !bays[n-1].Present {
			return Look{Effect: "off"}
		}
		b := bays[n-1]
		ok := func() { full.R, full.G, full.B = own(s, name, 0x2e, 0x9d, 0x4f) }
		switch {
		case b.Standby:
			ok()
			full.Brightness = 40
		case b.TempC != nil && *b.TempC >= s.HotC:
			full.R, full.G, full.B = 0xd9, 0x35, 0x2b
		case b.TempC != nil && *b.TempC >= s.WarmC:
			full.R, full.G, full.B = 0xe0, 0xa0, 0x00
		default:
			ok()
		}
		return full
	}
	return Look{Effect: "off"}
}

func (l Look) String() string {
	if l.Effect == "off" {
		return "off"
	}
	return fmt.Sprintf("#%02x%02x%02x %s", l.R, l.G, l.B, l.Effect)
}

// Step does one tick: it writes the LEDs whose look changed since the last successful write.
func (m *Manager) Step(s Settings, in Inputs) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.st.Enabled, m.st.Mode, m.st.Error = s.Enabled, s.Mode, ""
	if !s.Enabled {
		m.last = map[string]Look{} // after switching on again everything is written afresh
		return
	}
	want, night := Looks(m.names, s, in)
	m.st.Night = night
	unlock, err := m.lock()
	if err != nil {
		m.st.Error = err.Error()
		return
	}
	defer unlock()
	for _, n := range m.names {
		l := want[n]
		if prev, ok := m.last[n]; ok && prev == l {
			m.st.Looks[n] = l.String()
			continue
		}
		if err := m.ctl.Apply(n, l); err != nil {
			m.st.Error = fmt.Sprintf("%s: %v", n, err)
			return // retry on the next tick, nothing is remembered for this LED
		}
		m.last[n] = l
		m.st.Looks[n] = l.String()
	}
}
