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
	// Smart is "" for a healthy drive (or one that was not asked), "warn" for reallocated, pending or uncorrectable sectors and
	// "fail" when the drive reports that it is failing.
	Smart string
	// Zfs is "" for a drive in no pool or in a healthy one, "scrub" or "resilver" while its pool does that, and "fault" for a pool
	// member that is faulted, unavailable, offline or removed.
	Zfs string
}

// Jobs is what the Proxmox tasks (backup, sync, verify, prune, garbage collection; vzdump on VE) are doing.
type Jobs struct {
	Running bool // one of them runs now
	Failed  bool // the last run of one of them ended with an error
}

// JobInputs is what an Inputs may also give: the state of the Proxmox jobs.
type JobInputs interface {
	Jobs() Jobs
}

// States says which of these states the status mode shows. They are shown only while the LEDs are switched on at all.
type States struct {
	ZFS   bool `json:"zfs"`
	SMART bool `json:"smart"`
	Jobs  bool `json:"jobs"`
}

// Inputs are the facts the status mode follows.
type Inputs interface {
	Bays() []Bay // index 0 is bay 1
	NetLink() *bool
	NetSpeed() int // Mbit/s of the fastest port that has a link, 0 when unknown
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

// Shutdown makes the power LED signal that the NAS shuts down or reboots, like the plugin for Unraid: blinking or breathing in a
// colour of its own. Empty colour and effect take the defaults (orange, blinking).
type Shutdown struct {
	Enabled bool   `json:"enabled"`
	Color   string `json:"color"`  // #rrggbb
	Effect  string `json:"effect"` // blink or breath
}

// ShutdownTestFor is how long "Testen" shows the signal.
const ShutdownTestFor = 6 * time.Second

// look is the power LED with the signal, at a brightness (0..255).
func (sd Shutdown) look(brightness byte) Look {
	c := sd.Color
	if len(c) != 7 || c[0] != '#' {
		c = "#ff8c00"
	}
	r, g, b := hex(c)
	l := Look{R: r, G: g, B: b, Brightness: brightness, Effect: "blink", OnMs: 500, OffMs: 500}
	if sd.Effect == "breath" {
		l.Effect, l.OnMs, l.OffMs = "breath", 1200, 1200
	}
	return l
}

// SpeedSteps are the link speeds in Mbit/s that can have a colour; a speed in between takes the next lower one.
var SpeedSteps = []int{10, 100, 1000, 2500, 5000, 10000}

// SpeedDefaults are the colours of the steps: amber for 1 Gbit/s, green for 2.5 Gbit/s, so a slower negotiation stands out.
var SpeedDefaults = map[int]string{10: "#ff3b30", 100: "#ffffff", 1000: "#ffa000", 2500: "#00c853", 5000: "#00c8c8", 10000: "#ffffff"}

// SpeedColors colours the network LED by the negotiated link speed, so a cable that only negotiated 1 instead of 2.5 Gbit/s shows.
// Colors is keyed by the speed in Mbit/s as text ("1000"); a missing or invalid entry takes the default.
type SpeedColors struct {
	Enabled bool              `json:"enabled"`
	Colors  map[string]string `json:"colors"`
}

// colorFor is the colour of a link speed: the step at or below it, 10 Mbit/s for anything slower.
func (sc SpeedColors) colorFor(mbit int) (byte, byte, byte) {
	step := SpeedSteps[0]
	for _, s := range SpeedSteps {
		if mbit >= s {
			step = s
		}
	}
	c := sc.Colors[strconv.Itoa(step)]
	if len(c) != 7 || c[0] != '#' {
		c = SpeedDefaults[step]
	}
	return hex(c)
}

// Settings are what the page sets, read before every tick.
type Settings struct {
	Enabled    bool
	Mode       string // status or manual
	Brightness int    // percent 1..100
	Manual     map[string]ManualLook
	Night      Night
	WarmC      float64  // a bay at or above this temperature shows amber
	HotC       float64  // red
	Identify   []string // bays whose LED blinks white at full brightness, whatever the mode or the night mode says
	Speed      SpeedColors
	Shutdown   Shutdown
	States     States
	// ShutdownSignal shows the signal on the power LED now (the test, or the system going down); set by the manager.
	ShutdownSignal bool
}

// Status is what the page shows.
type Status struct {
	Enabled bool              `json:"enabled"`
	Mode    string            `json:"mode"`
	Night   bool              `json:"night"`
	Looks   map[string]string `json:"looks"` // LED name to "#rrggbb effect"
	// Identify is the bays that blink white right now and the seconds that are left.
	Identify map[string]int `json:"identify,omitempty"`
	Error    string         `json:"error,omitempty"`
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
	ident map[string]time.Time // bay to the moment its identify blink ends
	test  time.Time            // until then the power LED shows the shutdown signal (the test)
	down  bool                 // the system is going down: the signal stays and nothing else is written
	now   func() time.Time
}

// IdentifyFor is how long a bay blinks after "Identify".
const IdentifyFor = 30 * time.Second

// Identify makes the LED of a bay blink white (on) or hands it back (off), so the person at the NAS can tell which bay it is.
// It works only while the LED control is on and only for bays.
func (m *Manager) Identify(name string, on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	known := false
	for _, n := range m.names {
		known = known || n == name
	}
	if !known || !strings.HasPrefix(name, "disk") {
		return fmt.Errorf("%q is not a bay LED", name)
	}
	if !on {
		delete(m.ident, name)
		return nil
	}
	if !m.st.Enabled {
		return fmt.Errorf("LED control is off: switch it on first")
	}
	m.ident[name] = m.now().Add(IdentifyFor)
	return nil
}

// NewManager builds a manager for the LEDs names (power, netdev, disk1, ...). lock may be nil.
func NewManager(ctl *Controller, names []string, lock func() (func(), error)) *Manager {
	if lock == nil {
		lock = func() (func(), error) { return func() {}, nil }
	}
	return &Manager{ctl: ctl, names: names, last: map[string]Look{}, lock: lock, st: Status{Looks: map[string]string{}}, ident: map[string]time.Time{}, now: time.Now}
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
	st.Identify = map[string]int{}
	for k, until := range m.ident {
		if left := int((until.Sub(m.now()) + time.Second - 1) / time.Second); left > 0 {
			st.Identify[k] = left
		}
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
		if s.ShutdownSignal && n == "power" {
			l = s.Shutdown.look(scale(pct)) // the night mode still dims it
		}
		if pct == 0 {
			l.Effect = "off"
		}
		for _, id := range s.Identify {
			if id == n {
				l = Look{R: 255, G: 255, B: 255, Effect: "blink", Brightness: 255}
			}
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
		if ji, ok := in.(JobInputs); ok && s.States.Jobs {
			switch j := ji.Jobs(); {
			case j.Failed:
				return Look{R: 0xd9, G: 0x35, B: 0x2b, Brightness: 255, Effect: "blink", OnMs: 700, OffMs: 700}
			case j.Running:
				full.Effect, full.OnMs, full.OffMs = "breath", 1500, 1500
			}
		}
		return full
	case name == "netdev":
		switch l := in.NetLink(); {
		case l == nil:
			full.R, full.G, full.B = 255, 255, 255
			full.Brightness = 40
		case *l:
			if sp := in.NetSpeed(); s.Speed.Enabled && sp > 0 {
				full.R, full.G, full.B = s.Speed.colorFor(sp)
			} else {
				full.R, full.G, full.B = own(s, name, 0x2f, 0x7f, 0xd1)
			}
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
		pulse := func(r, g, bl byte, effect string, ms int) {
			full.R, full.G, full.B, full.Effect, full.OnMs, full.OffMs = r, g, bl, effect, ms, ms
		}
		switch {
		case (s.States.SMART && b.Smart == "fail") || (s.States.ZFS && b.Zfs == "fault"):
			pulse(0xd9, 0x35, 0x2b, "blink", 600)
		case b.TempC != nil && *b.TempC >= s.HotC:
			full.R, full.G, full.B = 0xd9, 0x35, 0x2b
		case s.States.SMART && b.Smart == "warn":
			pulse(0xe0, 0xa0, 0x00, "breath", 1500)
		case s.States.ZFS && b.Zfs == "resilver":
			pulse(0xff, 0x8c, 0x00, "breath", 1500)
		case s.States.ZFS && b.Zfs == "scrub":
			pulse(0x00, 0xc8, 0xc8, "breath", 1500)
		case b.Standby:
			ok()
			full.Brightness = 40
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
	if m.down {
		return // the shutdown signal stays on the power LED
	}
	s.ShutdownSignal = m.now().Before(m.test)
	if !s.Enabled {
		m.last = map[string]Look{} // after switching on again everything is written afresh
		m.st.Night = false         // with the control off the night mode does nothing
		m.ident = map[string]time.Time{}
		return
	}
	s.Identify = nil
	for n, until := range m.ident {
		if m.now().Before(until) {
			s.Identify = append(s.Identify, n)
		} else {
			delete(m.ident, n) // over: the next write puts the normal look back
		}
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

// ShutdownTest shows the signal on the power LED for ShutdownTestFor, whether or not it is switched on for a real shutdown.
func (m *Manager) ShutdownTest() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.st.Enabled {
		return fmt.Errorf("LED control is off: switch it on first")
	}
	m.test = m.now().Add(ShutdownTestFor)
	return nil
}

// SignalShutdown puts the signal on the power LED when it is switched on and the LED control is on; from then on nothing else
// is written. The caller has made sure the system really goes down (a plain restart of the service must not signal).
func (m *Manager) SignalShutdown(s Settings, in Inputs) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !s.Enabled || !s.Shutdown.Enabled || m.down {
		return nil
	}
	m.down = true
	s.ShutdownSignal = true
	want, _ := Looks(m.names, s, in)
	unlock, err := m.lock()
	if err != nil {
		return err
	}
	defer unlock()
	return m.ctl.Apply("power", want["power"])
}
