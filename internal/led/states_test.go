package led

import "testing"

type jobIn struct {
	in
	jobs Jobs
}

func (j jobIn) Jobs() Jobs { return j.jobs }

func withStates() Settings {
	s := settings()
	s.States = States{ZFS: true, SMART: true, Jobs: true}
	return s
}

func bayLook(t *testing.T, s Settings, bay Bay) Look {
	t.Helper()
	i := fixture()
	i.bays = []Bay{bay}
	got, _ := Looks([]string{"disk1"}, s, i)
	return got["disk1"]
}

func TestBayStates(t *testing.T) {
	ok := f(36)
	for _, c := range []struct {
		name    string
		bay     Bay
		effect  string
		r, g, b byte
	}{
		{"healthy", Bay{Present: true, TempC: ok}, "static", 0x2e, 0x9d, 0x4f},
		{"smart fails", Bay{Present: true, TempC: ok, Smart: "fail"}, "blink", 0xd9, 0x35, 0x2b},
		{"zfs member faulted", Bay{Present: true, TempC: ok, Zfs: "fault"}, "blink", 0xd9, 0x35, 0x2b},
		{"smart warns", Bay{Present: true, TempC: ok, Smart: "warn"}, "breath", 0xe0, 0xa0, 0x00},
		{"resilver", Bay{Present: true, TempC: ok, Zfs: "resilver"}, "breath", 0xff, 0x8c, 0x00},
		{"scrub", Bay{Present: true, TempC: ok, Zfs: "scrub"}, "breath", 0x00, 0xc8, 0xc8},
		{"hot beats warn, resilver and scrub", Bay{Present: true, TempC: f(60), Smart: "warn", Zfs: "scrub"}, "static", 0xd9, 0x35, 0x2b},
		{"a fault beats the heat", Bay{Present: true, TempC: f(60), Smart: "fail"}, "blink", 0xd9, 0x35, 0x2b},
		{"warn beats resilver", Bay{Present: true, TempC: ok, Smart: "warn", Zfs: "resilver"}, "breath", 0xe0, 0xa0, 0x00},
		{"resilver beats scrub and warm", Bay{Present: true, TempC: f(47), Zfs: "resilver"}, "breath", 0xff, 0x8c, 0x00},
		{"warm stays amber", Bay{Present: true, TempC: f(47)}, "static", 0xe0, 0xa0, 0x00},
	} {
		l := bayLook(t, withStates(), c.bay)
		if l.Effect != c.effect || l.R != c.r || l.G != c.g || l.B != c.b {
			t.Errorf("%s: %+v", c.name, l)
		}
	}
}

func TestBayStatesAreOptional(t *testing.T) {
	// Without the switch the states change nothing: the look is the one of a healthy drive.
	for _, bay := range []Bay{{Present: true, TempC: f(36), Smart: "fail"}, {Present: true, TempC: f(36), Zfs: "fault"}, {Present: true, TempC: f(36), Zfs: "scrub"}, {Present: true, TempC: f(36), Smart: "warn"}} {
		if l := bayLook(t, settings(), bay); l.Effect != "static" || l.R != 0x2e {
			t.Errorf("%+v with the states off: %+v", bay, l)
		}
	}
	s := withStates()
	s.States.SMART = false
	if l := bayLook(t, s, Bay{Present: true, TempC: f(36), Smart: "fail"}); l.Effect != "static" {
		t.Errorf("smart switched off: %+v", l)
	}
	if l := bayLook(t, s, Bay{Present: true, TempC: f(36), Zfs: "fault"}); l.Effect != "blink" {
		t.Errorf("zfs still on: %+v", l)
	}
}

func TestStandbyDriveStaysDimUnlessItHasAProblem(t *testing.T) {
	dim := bayLook(t, withStates(), Bay{Present: true, Standby: true})
	full := bayLook(t, withStates(), Bay{Present: true, TempC: f(36)})
	if dim.Brightness >= full.Brightness || dim.Effect != "static" {
		t.Errorf("a sleeping healthy drive is dimmer than an awake one: %d against %d", dim.Brightness, full.Brightness)
	}
	if l := bayLook(t, withStates(), Bay{Present: true, Standby: true, Zfs: "fault"}); l.Effect != "blink" || l.Brightness != full.Brightness {
		t.Errorf("a faulted member shows at full brightness even while it sleeps: %d %s", l.Brightness, l.Effect)
	}
}

func TestPowerLEDShowsTheJobs(t *testing.T) {
	look := func(s Settings, j Jobs) Look {
		i := jobIn{in: fixture(), jobs: j}
		got, _ := Looks([]string{"power"}, s, i)
		return got["power"]
	}
	if l := look(withStates(), Jobs{Failed: true}); l.Effect != "blink" || l.R != 0xd9 {
		t.Errorf("a failed job blinks red: %+v", l)
	}
	if l := look(withStates(), Jobs{Running: true}); l.Effect != "breath" || l.R != 255 {
		t.Errorf("a running job breathes in the colour of the LED: %+v", l)
	}
	if l := look(withStates(), Jobs{Running: true, Failed: true}); l.Effect != "blink" {
		t.Errorf("failure beats running: %+v", l)
	}
	s := withStates()
	s.States.Jobs = false
	if l := look(s, Jobs{Failed: true}); l.Effect == "blink" && l.R == 0xd9 {
		t.Errorf("jobs switched off: %+v", l)
	}
	// An input without jobs (the demo before it knows them, the tests above) changes nothing.
	got, _ := Looks([]string{"power"}, withStates(), fixture())
	if got["power"].Effect != "breath" || got["power"].R != 255 { // the test settings have their own breathing orange
		t.Errorf("no job inputs: %+v", got["power"])
	}
}

func TestShutdownSignalBeatsAFailedJob(t *testing.T) {
	s := withStates()
	s.Shutdown = Shutdown{Enabled: true}
	s.ShutdownSignal = true
	i := jobIn{in: fixture(), jobs: Jobs{Failed: true}}
	got, _ := Looks([]string{"power"}, s, i)
	if got["power"].R != 0xff || got["power"].G != 0x8c {
		t.Errorf("the shutdown signal is orange: %+v", got["power"])
	}
}
