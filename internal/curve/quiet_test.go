package curve

import (
	"testing"
	"time"
)

func at(day, h, m int) time.Time { // 2026-12-14 is a Monday
	return time.Date(2026, 12, 14+day, h, m, 0, 0, time.Local)
}

func TestQuietActive(t *testing.T) {
	night := Quiet{Enabled: true, From: "23:00", To: "07:00", Pct: 40}
	for _, c := range []struct {
		name string
		q    Quiet
		t    time.Time
		want bool
	}{
		{"off", Quiet{From: "23:00", To: "07:00", Pct: 40}, at(0, 23, 30), false},
		{"inside before midnight", night, at(0, 23, 30), true},
		{"inside after midnight", night, at(1, 3, 0), true},
		{"the start is inside", night, at(0, 23, 0), true},
		{"the end is outside", night, at(1, 7, 0), false},
		{"daytime", night, at(0, 12, 0), false},
		{"same-day window inside", Quiet{Enabled: true, From: "09:00", To: "17:00", Pct: 30}, at(2, 12, 0), true},
		{"same-day window outside", Quiet{Enabled: true, From: "09:00", To: "17:00", Pct: 30}, at(2, 18, 0), false},
		{"equal times never match", Quiet{Enabled: true, From: "08:00", To: "08:00", Pct: 30}, at(0, 8, 0), false},
		{"unreadable times never match", Quiet{Enabled: true, From: "x", To: "07:00", Pct: 30}, at(0, 3, 0), false},
		// 23:00-07:00 on Friday only: Saturday 03:00 is quiet, Friday 03:00 is not
		{"the window belongs to its start day, after midnight", Quiet{Enabled: true, From: "23:00", To: "07:00", Pct: 40, Days: []bool{false, false, false, false, true, false, false}}, at(5, 3, 0), true},
		{"friday morning is not part of it", Quiet{Enabled: true, From: "23:00", To: "07:00", Pct: 40, Days: []bool{false, false, false, false, true, false, false}}, at(4, 3, 0), false},
		{"friday night", Quiet{Enabled: true, From: "23:00", To: "07:00", Pct: 40, Days: []bool{false, false, false, false, true, false, false}}, at(4, 23, 30), true},
		{"saturday night is not part of it", Quiet{Enabled: true, From: "23:00", To: "07:00", Pct: 40, Days: []bool{false, false, false, false, true, false, false}}, at(5, 23, 30), false},
	} {
		if got := c.q.Active(c.t); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestQuietValidate(t *testing.T) {
	if err := (Quiet{Enabled: true, From: "23:00", To: "07:00", Pct: 40}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (Quiet{Pct: 40}).Validate(); err != nil {
		t.Errorf("a window that is off may have no times: %v", err)
	}
	for name, q := range map[string]Quiet{
		"cap too low":   {Enabled: true, From: "23:00", To: "07:00", Pct: 10},
		"cap too high":  {Enabled: true, From: "23:00", To: "07:00", Pct: 95},
		"bad time":      {Enabled: true, From: "25:00", To: "07:00", Pct: 40},
		"time shape":    {Enabled: true, From: "7:00", To: "07:00", Pct: 40},
		"no time on":    {Enabled: true, Pct: 40},
		"six days":      {Enabled: true, From: "23:00", To: "07:00", Pct: 40, Days: make([]bool, 6)},
		"junk when off": {From: "xx", To: "07:00", Pct: 40},
	} {
		if q.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestDeadband(t *testing.T) {
	for _, c := range []struct{ held, target, band, use int }{
		{-1, 40, 3, 40},   // nothing held yet: take it
		{40, 42, 3, 40},   // a change below the band is held
		{40, 43, 3, 43},   // a change of the band is taken
		{40, 37, 3, 37},   // also downwards
		{40, 38, 3, 40},   // held
		{40, 41, 0, 41},   // no band
		{40, 100, 3, 100}, // full speed is never held back
		{99, 100, 5, 100},
	} {
		use, held := Deadband(c.held, c.target, c.band)
		if use != c.use || held != c.use {
			t.Errorf("held %d target %d band %d: %d/%d, want %d", c.held, c.target, c.band, use, held, c.use)
		}
	}
}
