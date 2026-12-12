package history

import (
	"testing"
	"time"
)

func f(v float64) *float64 { return &v }
func i(v int) *int         { return &v }

func TestRingKeepsTheNewest(t *testing.T) {
	r := New(3)
	now := time.Unix(1000, 0)
	for n := 0; n < 5; n++ {
		r.Add(Sample{T: now.Unix() + int64(n), CPU: f(float64(n))})
	}
	got := r.Query(time.Hour, now.Add(10*time.Second), 100)
	if len(got.Samples) != 3 || *got.Samples[0].CPU != 2 || *got.Samples[2].CPU != 4 {
		t.Errorf("only the three newest stay: %+v", got.Samples)
	}
	if got.Since != 1000 {
		t.Errorf("recording began at the first sample, not at the oldest kept: %d", got.Since)
	}
}

func TestQueryWindowAndThinning(t *testing.T) {
	r := New(1000)
	now := time.Unix(100000, 0)
	for n := 0; n < 600; n++ { // ten minutes, one per second... older than an hour must not appear
		r.Add(Sample{T: now.Unix() - int64(600-n), CPU: f(40), Duty: i(30), Driver: "cpu"})
	}
	r.Add(Sample{T: now.Unix() - 7200, CPU: f(99)})
	got := r.Query(time.Hour, now, 100)
	if len(got.Samples) > 100 || len(got.Samples) < 90 {
		t.Errorf("thinned to about 100 points, got %d", len(got.Samples))
	}
	for _, s := range got.Samples {
		if *s.CPU != 40 || *s.Duty != 30 || s.Driver != "cpu" {
			t.Fatalf("an average of equal values stays: %+v", s)
		}
	}
	if len(New(10).Query(time.Hour, now, 10).Samples) != 0 {
		t.Error("an empty recorder gives an empty list")
	}
}

func TestMergeSkipsMissingValues(t *testing.T) {
	m := merge([]Sample{{T: 1, CPU: f(40)}, {T: 2}, {T: 3, CPU: f(50), RPM: i(900)}})
	if *m.CPU != 45 || *m.RPM != 900 || m.Disk != nil || m.T != 3 {
		t.Errorf("%+v", m)
	}
}
