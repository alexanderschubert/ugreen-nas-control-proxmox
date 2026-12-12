// Package curve turns a temperature into a fan speed. Pure functions, no I/O.
package curve

import (
	"errors"
	"fmt"
)

// Point is one curve point: temperature in °C and fan speed in percent.
type Point struct {
	Temp float64 `json:"temp"`
	Pct  float64 `json:"pct"`
}

// Presets are the fixed curves of the modes quiet, standard and performance.
var Presets = map[string][]Point{
	"quiet":       {{40, 20}, {50, 30}, {60, 55}, {70, 100}},
	"standard":    {{40, 25}, {50, 40}, {60, 65}, {70, 100}},
	"performance": {{40, 35}, {50, 55}, {60, 80}, {70, 100}},
}

// Validate checks that temperatures rise strictly and speeds stay within 0..100.
func Validate(points []Point) error {
	if len(points) < 2 {
		return errors.New("a curve needs at least two points")
	}
	for i, p := range points {
		if p.Pct < 0 || p.Pct > 100 {
			return fmt.Errorf("point %d: speed %.0f %% is outside 0..100", i+1, p.Pct)
		}
		if i > 0 && p.Temp <= points[i-1].Temp {
			return fmt.Errorf("point %d: temperatures must rise from top to bottom", i+1)
		}
	}
	return nil
}

// Interp gives the speed at temp: the first point's speed below the curve, the last point's above it,
// a straight line in between.
func Interp(points []Point, temp float64) float64 {
	if len(points) == 0 {
		return 0
	}
	if temp <= points[0].Temp {
		return points[0].Pct
	}
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		if temp <= b.Temp {
			return a.Pct + (b.Pct-a.Pct)*(temp-a.Temp)/(b.Temp-a.Temp)
		}
	}
	return points[len(points)-1].Pct
}

// Limits are the emergency limits that always come before the curve.
type Limits struct {
	CPU  float64 `json:"cpu"`
	Disk float64 `json:"disk"`
}

// Input is what one decision needs. A nil temperature means "not readable".
type Input struct {
	CPU     *float64
	DiskMax *float64
}

// Decision is the result of Target.
type Decision struct {
	Pct       float64 `json:"pct"`
	Emergency bool    `json:"emergency"`
	Reason    string  `json:"reason"`
}

// Target decides the speed. An unreadable CPU temperature or a reached limit means 100 %.
// The curve follows the hotter of CPU and disks; the result never falls below minPct.
func Target(points []Point, in Input, lim Limits, minPct float64) Decision {
	if in.CPU == nil {
		return Decision{Pct: 100, Emergency: true, Reason: "CPU temperature unreadable"}
	}
	if *in.CPU >= lim.CPU {
		return Decision{Pct: 100, Emergency: true, Reason: "CPU limit reached"}
	}
	if in.DiskMax != nil && *in.DiskMax >= lim.Disk {
		return Decision{Pct: 100, Emergency: true, Reason: "disk limit reached"}
	}
	t := *in.CPU
	reason := "curve follows the CPU"
	if in.DiskMax != nil && *in.DiskMax > t {
		t = *in.DiskMax
		reason = "curve follows the hottest disk"
	}
	pct := Interp(points, t)
	if pct < minPct {
		pct, reason = minPct, "lowest fan speed held"
	}
	return Decision{Pct: pct, Reason: reason}
}
