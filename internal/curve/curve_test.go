package curve

import "testing"

func f(v float64) *float64 { return &v }

func TestInterp(t *testing.T) {
	p := Presets["standard"]
	cases := []struct{ temp, want float64 }{{30, 25}, {40, 25}, {45, 32.5}, {70, 100}, {90, 100}}
	for _, c := range cases {
		if got := Interp(p, c.temp); got != c.want {
			t.Errorf("Interp(%v) = %v, want %v", c.temp, got, c.want)
		}
	}
}

func TestValidate(t *testing.T) {
	if err := Validate(Presets["quiet"]); err != nil {
		t.Fatal(err)
	}
	if Validate([]Point{{40, 20}}) == nil {
		t.Error("one point must fail")
	}
	if Validate([]Point{{40, 20}, {40, 30}}) == nil {
		t.Error("equal temperatures must fail")
	}
	if Validate([]Point{{40, 20}, {50, 120}}) == nil {
		t.Error("speed above 100 must fail")
	}
}

func TestTarget(t *testing.T) {
	lim := Limits{CPU: 90, Disk: 55}
	p := Presets["standard"]
	if d := Target(p, Input{}, lim, 20); !d.Emergency || d.Pct != 100 {
		t.Errorf("unreadable CPU: %+v", d)
	}
	if d := Target(p, Input{CPU: f(91)}, lim, 20); !d.Emergency {
		t.Errorf("CPU limit: %+v", d)
	}
	if d := Target(p, Input{CPU: f(40), DiskMax: f(56)}, lim, 20); !d.Emergency {
		t.Errorf("disk limit: %+v", d)
	}
	if d := Target(p, Input{CPU: f(45), DiskMax: f(50)}, lim, 20); d.Pct != 40 || d.Reason != "curve follows the hottest disk" {
		t.Errorf("disk is hotter: %+v", d)
	}
	if d := Target(p, Input{CPU: f(30)}, lim, 40); d.Pct != 40 || d.Reason != "lowest fan speed held" {
		t.Errorf("minimum: %+v", d)
	}
}
