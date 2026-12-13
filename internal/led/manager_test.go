package led

import (
	"testing"
	"time"
)

type in struct {
	bays  []Bay
	link  *bool
	speed int
	now   time.Time
}

func (i in) Bays() []Bay    { return i.bays }
func (i in) NetLink() *bool { return i.link }
func (i in) NetSpeed() int  { return i.speed }
func (i in) Now() time.Time { return i.now }

func f(v float64) *float64 { return &v }
func b(v bool) *bool       { return &v }

func settings() Settings {
	return Settings{Enabled: true, Mode: "status", Brightness: 80, WarmC: 45, HotC: 55,
		Manual: map[string]ManualLook{"power": {Color: "#ff8000", Effect: "breath"}}}
}

func fixture() in {
	return in{bays: []Bay{{Present: true, TempC: f(36)}, {Present: true, TempC: f(47)}}, link: b(true), now: time.Date(2026, 12, 12, 14, 0, 0, 0, time.UTC)}
}

var names = []string{"power", "netdev", "disk1", "disk2"}

func TestStatusLooks(t *testing.T) {
	got, _ := Looks(names, settings(), fixture())
	if got["power"].R != 255 || got["power"].Brightness != 204 { // 80 %
		t.Errorf("power %+v", got["power"])
	}
	if got["netdev"].B != 0xd1 {
		t.Errorf("link up is blue: %+v", got["netdev"])
	}
	if got["disk1"].G != 0x9d || got["disk2"].R != 0xe0 {
		t.Errorf("36 C green, 47 C amber: %+v %+v", got["disk1"], got["disk2"])
	}
	i := fixture()
	i.link = b(false)
	i.bays = []Bay{{Present: true, TempC: f(60)}, {Present: false}}
	got, _ = Looks(names, settings(), i)
	if got["netdev"].R != 0xd9 || got["disk1"].R != 0xd9 || got["disk2"].Effect != "off" {
		t.Errorf("no link red, 60 C red, empty off: %+v", got)
	}
	i.bays = []Bay{{Present: true, Standby: true}}
	got, _ = Looks(names, settings(), i)
	if got["disk1"].Brightness >= 204/2 {
		t.Errorf("standby is dimmed: %+v", got["disk1"])
	}
}

func TestManualAndNight(t *testing.T) {
	s := settings()
	s.Mode = "manual"
	got, _ := Looks(names, s, fixture())
	if got["power"].R != 255 || got["power"].G != 128 || got["power"].Effect != "breath" {
		t.Errorf("manual %+v", got["power"])
	}
	if got["netdev"].Effect != "static" || got["netdev"].R != 255 {
		t.Errorf("unset manual LED is white static: %+v", got["netdev"])
	}
	s.Night = Night{Enabled: true, From: 22, To: 7, Brightness: 10}
	i := fixture()
	i.now = time.Date(2026, 12, 12, 23, 30, 0, 0, time.UTC)
	got, night := Looks(names, s, i)
	if !night || got["power"].Brightness != 25 {
		t.Errorf("night 10 %%: %v %+v", night, got["power"])
	}
	i.now = time.Date(2026, 12, 12, 3, 0, 0, 0, time.UTC)
	if _, night := Looks(names, s, i); !night {
		t.Error("the window crosses midnight")
	}
	s.Night.Brightness = 0
	got, _ = Looks(names, s, i)
	if got["power"].Effect != "off" {
		t.Error("night brightness 0 switches off")
	}
}

func TestStepWritesOnlyChanges(t *testing.T) {
	fio := &fakeIO{ack: 1}
	m := NewManager(ctl(fio, false), names, nil)
	m.Step(settings(), fixture())
	first := len(fio.writes)
	if first == 0 {
		t.Fatal("first tick must write")
	}
	m.Step(settings(), fixture())
	if len(fio.writes) != first {
		t.Error("an unchanged look must not be written again")
	}
	i := fixture()
	i.bays[0].TempC = f(50)
	m.Step(settings(), i)
	if len(fio.writes) == first {
		t.Error("a changed bay must be written")
	}
}

func TestOffWritesNothing(t *testing.T) {
	fio := &fakeIO{ack: 1}
	m := NewManager(ctl(fio, false), names, nil)
	s := settings()
	s.Enabled = false
	m.Step(s, fixture())
	if len(fio.writes) != 0 || m.Status().Enabled {
		t.Error("with the switch off nothing is written")
	}
}

func TestErrorRetries(t *testing.T) {
	fio := &fakeIO{ack: 0}
	m := NewManager(ctl(fio, false), names, nil)
	m.Step(settings(), fixture())
	if m.Status().Error == "" {
		t.Fatal("an unacknowledged write must show an error")
	}
	fio.ack = 1
	fio.writes = nil
	m.Step(settings(), fixture())
	if m.Status().Error != "" || len(fio.writes) == 0 {
		t.Errorf("the next tick must retry: %+v", m.Status())
	}
}

func TestStatusUsesTheChosenColours(t *testing.T) {
	s := settings()
	s.Manual = map[string]ManualLook{
		"power":  {Color: "#ff8000", Effect: "breath"},
		"netdev": {Color: "#00ff00", Effect: "blink"}, // the effect counts for the power LED only
		"disk1":  {Color: "#112233"},
		"disk2":  {Color: "nonsense"}, // not a colour: the default stays
	}
	got, _ := Looks(names, s, fixture())
	if p := got["power"]; p.R != 0xff || p.G != 0x80 || p.B != 0 || p.Effect != "breath" {
		t.Errorf("power %+v", p)
	}
	if n := got["netdev"]; n.G != 0xff || n.Effect != "static" {
		t.Errorf("network link up uses its colour, static: %+v", n)
	}
	if d := got["disk1"]; d.R != 0x11 || d.G != 0x22 || d.B != 0x33 {
		t.Errorf("a fine bay uses its colour: %+v", d)
	}
	if d := got["disk2"]; d.R != 0xe0 { // 47 C stays amber, the warning colour is not configurable
		t.Errorf("warm bay stays amber: %+v", d)
	}
	i := fixture()
	i.link = b(false)
	got, _ = Looks(names, s, i)
	if got["netdev"].R != 0xd9 {
		t.Errorf("no link stays red: %+v", got["netdev"])
	}
}

func TestIdentify(t *testing.T) {
	fio := &fakeIO{ack: 1}
	m := NewManager(ctl(fio, false), names, nil)
	clock := time.Date(2026, 12, 12, 14, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return clock }
	if err := m.Identify("disk1", true); err == nil {
		t.Error("identify must refuse while the LED control is off")
	}
	m.Step(settings(), fixture()) // switches the manager on
	if err := m.Identify("power", true); err == nil {
		t.Error("only bays can be identified")
	}
	if err := m.Identify("disk9", true); err == nil {
		t.Error("an unknown LED is refused")
	}
	if err := m.Identify("disk2", true); err != nil {
		t.Fatal(err)
	}
	if left := m.Status().Identify["disk2"]; left != 30 {
		t.Errorf("30 seconds left, got %d", left)
	}
	m.Step(settings(), fixture())
	if got := m.Status().Looks["disk2"]; got != "#ffffff blink" {
		t.Errorf("identified bay blinks white: %q", got)
	}
	if got := m.Status().Looks["disk1"]; got == "#ffffff blink" {
		t.Errorf("the other bay is untouched: %q", got)
	}
	clock = clock.Add(31 * time.Second)
	m.Step(settings(), fixture())
	if got := m.Status().Looks["disk2"]; got == "#ffffff blink" || len(m.Status().Identify) != 0 {
		t.Errorf("after 30 s the normal look is back: %q %v", got, m.Status().Identify)
	}
	m.Identify("disk1", true)
	m.Identify("disk1", false)
	m.Step(settings(), fixture())
	if got := m.Status().Looks["disk1"]; got == "#ffffff blink" {
		t.Errorf("stop hands the bay back: %q", got)
	}
	s := settings()
	s.Enabled = false
	m.Identify("disk1", true) // refused: off
	m.Step(s, fixture())
	if len(m.Status().Identify) != 0 {
		t.Error("switching the control off ends an identify")
	}
}

func TestIdentifyBeatsNightMode(t *testing.T) {
	s := settings()
	s.Night = Night{Enabled: true, From: 0, To: 23, Brightness: 0}
	s.Identify = []string{"disk1"}
	got, _ := Looks(names, s, fixture())
	if got["disk1"].Effect != "blink" || got["disk1"].Brightness != 255 {
		t.Errorf("identify shows at full brightness even when the night switches everything off: %+v", got["disk1"])
	}
	if got["disk2"].Effect != "off" {
		t.Errorf("the rest stays off: %+v", got["disk2"])
	}
}

func TestNetworkColourByLinkSpeed(t *testing.T) {
	s := settings()
	s.Speed = SpeedColors{Enabled: true, Colors: map[string]string{"1000": "#ffa000", "2500": "#00ff00", "5000": "nonsense"}}
	i := fixture()
	for _, c := range []struct {
		mbit    int
		r, g, b byte
	}{{10, 0xff, 0x3b, 0x30}, {100, 255, 255, 255}, {1000, 0xff, 0xa0, 0}, {2500, 0, 255, 0}, {5000, 0, 0xc8, 0xc8}, {25000, 255, 255, 255}, {2000, 0xff, 0xa0, 0}, {1, 0xff, 0x3b, 0x30}} {
		i.speed = c.mbit
		got, _ := Looks(names, s, i)
		if n := got["netdev"]; n.R != c.r || n.G != c.g || n.B != c.b {
			t.Errorf("%d Mbit/s: %+v", c.mbit, n)
		}
	}
	i.speed = 0
	got, _ := Looks(names, s, i)
	if got["netdev"].B != 0xd1 {
		t.Errorf("an unknown speed keeps the normal link colour: %+v", got["netdev"])
	}
	i.speed = 1000
	s.Speed.Enabled = false
	got, _ = Looks(names, s, i)
	if got["netdev"].B != 0xd1 {
		t.Errorf("switched off: the normal link colour: %+v", got["netdev"])
	}
	s.Speed.Enabled = true
	i.link = b(false)
	got, _ = Looks(names, s, i)
	if got["netdev"].R != 0xd9 {
		t.Errorf("no link stays red: %+v", got["netdev"])
	}
}

func TestNightFlagEndsWithTheControl(t *testing.T) {
	m := NewManager(ctl(&fakeIO{ack: 1}, false), names, nil)
	s := settings()
	s.Night = Night{Enabled: true, From: 0, To: 23, Brightness: 10}
	m.Step(s, fixture())
	if !m.Status().Night {
		t.Fatal("inside the window the status says night")
	}
	s.Enabled = false
	m.Step(s, fixture())
	if m.Status().Night {
		t.Error("with the control off there is no night mode to show")
	}
}

func TestShutdownTest(t *testing.T) {
	fio := &fakeIO{ack: 1}
	m := NewManager(ctl(fio, false), names, nil)
	clock := time.Date(2026, 12, 12, 14, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return clock }
	if err := m.ShutdownTest(); err == nil {
		t.Error("the test must refuse while the LED control is off")
	}
	s := settings()
	s.Shutdown = Shutdown{Color: "#ff8c00", Effect: "breath"} // not switched on: the test shows it anyway
	m.Step(s, fixture())
	if err := m.ShutdownTest(); err != nil {
		t.Fatal(err)
	}
	m.Step(s, fixture())
	if got := m.Status().Looks["power"]; got != "#ff8c00 breath" {
		t.Errorf("the test shows the signal on the power LED: %q", got)
	}
	if got := m.Status().Looks["netdev"]; got == "#ff8c00 breath" {
		t.Errorf("only the power LED: %q", got)
	}
	clock = clock.Add(7 * time.Second)
	m.Step(s, fixture())
	if got := m.Status().Looks["power"]; got == "#ff8c00 breath" {
		t.Errorf("after 6 s the normal look is back: %q", got)
	}
}

func TestSignalShutdown(t *testing.T) {
	fio := &fakeIO{ack: 1}
	m := NewManager(ctl(fio, false), names, nil)
	s := settings()
	m.Step(s, fixture())
	n := len(fio.writes)
	if err := m.SignalShutdown(s, fixture()); err != nil || len(fio.writes) != n { // not switched on for shutdown
		t.Errorf("without the setting nothing is written: %v", err)
	}
	s.Shutdown = Shutdown{Enabled: true, Color: "#ff8c00", Effect: "blink"}
	if err := m.SignalShutdown(s, fixture()); err != nil {
		t.Fatal(err)
	}
	if len(fio.writes) == n {
		t.Fatal("the signal is written")
	}
	n = len(fio.writes)
	m.Step(settings(), fixture())
	if len(fio.writes) != n {
		t.Error("after the signal nothing else is written to the LEDs")
	}
	off := settings()
	off.Enabled = false
	off.Shutdown = s.Shutdown
	m2 := NewManager(ctl(&fakeIO{ack: 1}, false), names, nil)
	if err := m2.SignalShutdown(off, fixture()); err != nil {
		t.Error(err)
	}
}

func TestShutdownLookFollowsNightMode(t *testing.T) {
	s := settings()
	s.Shutdown = Shutdown{Enabled: true, Color: "#ff0000", Effect: "blink"}
	s.ShutdownSignal = true
	s.Night = Night{Enabled: true, From: 0, To: 23, Brightness: 10}
	got, night := Looks(names, s, fixture())
	if !night || got["power"].R != 255 || got["power"].Brightness != 25 || got["power"].Effect != "blink" || got["power"].OnMs != 500 {
		t.Errorf("night dims the signal: %+v", got["power"])
	}
	s.Night.Brightness = 0
	got, _ = Looks(names, s, fixture())
	if got["power"].Effect != "off" {
		t.Errorf("night off switches the signal off: %+v", got["power"])
	}
}
