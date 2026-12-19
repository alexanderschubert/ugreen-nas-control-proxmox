package curve

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Quiet is a window of the day in which the fan may not run faster than Pct, for the night or for hours when someone sits next to the
// NAS. The emergency limits are never capped: a reached limit runs the fan at full speed whatever the window says.
//
// The rules of the window follow the quiet hours of the Unraid plugin (MIT, backend/internal/fan/schedule.go): local wall-clock time, a window
// that crosses midnight belongs to the day it starts on.
type Quiet struct {
	Enabled bool   `json:"enabled"`
	From    string `json:"from"` // HH:MM
	To      string `json:"to"`   // HH:MM; earlier than From: the window ends the next morning
	// Days says on which days the window starts, Monday first. Empty means every day.
	Days []bool `json:"days"`
	// Pct is the highest speed inside the window.
	Pct int `json:"pct"`
}

// QuietMinPct and QuietMaxPct are the range of the cap.
const (
	QuietMinPct = 20
	QuietMaxPct = 90
)

func minutes(s string) (int, error) {
	h, m, ok := strings.Cut(s, ":")
	hh, e1 := strconv.Atoi(h)
	mm, e2 := strconv.Atoi(m)
	if !ok || len(h) != 2 || len(m) != 2 || e1 != nil || e2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, fmt.Errorf("time %q: HH:MM", s)
	}
	return hh*60 + mm, nil
}

// Validate checks the window. A window that is off needs no times, but what is there must still be readable or empty.
func (q Quiet) Validate() error {
	if q.Pct < QuietMinPct || q.Pct > QuietMaxPct {
		return fmt.Errorf("quiet hours: the highest speed is %d..%d %%", QuietMinPct, QuietMaxPct)
	}
	if len(q.Days) != 0 && len(q.Days) != 7 {
		return fmt.Errorf("quiet hours: seven days, Monday first")
	}
	for _, s := range []string{q.From, q.To} {
		if s == "" && !q.Enabled {
			continue
		}
		if _, err := minutes(s); err != nil {
			return fmt.Errorf("quiet hours: %w", err)
		}
	}
	return nil
}

// Active says whether the window covers t, in the local time of t.
func (q Quiet) Active(t time.Time) bool {
	if !q.Enabled {
		return false
	}
	from, e1 := minutes(q.From)
	to, e2 := minutes(q.To)
	if e1 != nil || e2 != nil || from == to {
		return false
	}
	day := (int(t.Weekday()) + 6) % 7 // Monday = 0
	on := func(d int) bool { return len(q.Days) == 0 || q.Days[d] }
	m := t.Hour()*60 + t.Minute()
	if from < to {
		return on(day) && m >= from && m < to
	}
	if m >= from {
		return on(day)
	}
	return m < to && on((day+6)%7)
}

// Deadband holds the speed: a new target is only taken when it differs from the one taken last by at least band percent (0: always). 100 %
// is never held back. held is the target taken last, -1 for none; the new held target comes back with the speed to use.
func Deadband(held, target, band int) (use, newHeld int) {
	if held >= 0 && target < 100 && band > 0 {
		d := target - held
		if d < 0 {
			d = -d
		}
		if d < band {
			return held, held
		}
	}
	return target, target
}
