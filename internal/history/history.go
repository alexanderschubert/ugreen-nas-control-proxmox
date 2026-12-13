// Package history keeps the last hours of fan speed and temperatures in memory, like the fan history of the Unraid plugin:
// nothing is written to disk and the history starts again when the service restarts.
package history

import (
	"sync"
	"time"
)

// Sample is one measurement. A missing value is nil.
type Sample struct {
	T      int64    `json:"t"` // unix seconds
	CPU    *float64 `json:"cpu"`
	Disk   *float64 `json:"disk"` // the hottest disk
	RPM    *int     `json:"rpm"`
	Duty   *int     `json:"duty"`   // percent the fan runs at
	Target *int     `json:"target"` // percent the curve asks for
	Driver string   `json:"driver"` // what drives the curve: cpu, hdd|ssd|nvme:<dev> (the hottest drive), disk, emergency or empty
}

// Result is the answer to a query: when the recording began and the samples, thinned to a number a chart can draw.
type Result struct {
	Since   int64    `json:"since"`
	Now     int64    `json:"now"` // the end of the window; the chart's time axis ends here
	Samples []Sample `json:"samples"`
}

// Recorder is a ring of samples.
type Recorder struct {
	mu    sync.Mutex
	buf   []Sample
	max   int
	since int64
}

// New keeps at most capacity samples (8640 are 24 hours at one every ten seconds).
func New(capacity int) *Recorder { return &Recorder{max: capacity} }

// Add appends a sample and drops the oldest ones beyond the capacity.
func (r *Recorder) Add(s Sample) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.since == 0 || (len(r.buf) == 0 && s.T < r.since) {
		r.since = s.T
	}
	r.buf = append(r.buf, s)
	if len(r.buf) > r.max {
		r.buf = append([]Sample(nil), r.buf[len(r.buf)-r.max:]...)
	}
}

// Query gives the samples of the last window up to now, averaged into at most points buckets.
func (r *Recorder) Query(window time.Duration, now time.Time, points int) Result {
	r.mu.Lock()
	defer r.mu.Unlock()
	from := now.Add(-window).Unix()
	var in []Sample
	for _, s := range r.buf {
		if s.T >= from {
			in = append(in, s)
		}
	}
	res := Result{Since: r.since, Now: now.Unix(), Samples: []Sample{}}
	if len(in) == 0 {
		return res
	}
	step := (len(in) + points - 1) / points
	if step < 1 {
		step = 1
	}
	for i := 0; i < len(in); i += step {
		end := min(i+step, len(in))
		res.Samples = append(res.Samples, merge(in[i:end]))
	}
	return res
}

// merge averages the values of a bucket and takes the last time and driver.
func merge(b []Sample) Sample {
	out := Sample{T: b[len(b)-1].T, Driver: b[len(b)-1].Driver}
	var cpu, disk, duty, target, rpm float64
	var nc, nd, nu, nt, nr int
	for _, s := range b {
		if s.CPU != nil {
			cpu += *s.CPU
			nc++
		}
		if s.Disk != nil {
			disk += *s.Disk
			nd++
		}
		if s.Duty != nil {
			duty += float64(*s.Duty)
			nu++
		}
		if s.Target != nil {
			target += float64(*s.Target)
			nt++
		}
		if s.RPM != nil {
			rpm += float64(*s.RPM)
			nr++
		}
	}
	if nc > 0 {
		v := cpu / float64(nc)
		out.CPU = &v
	}
	if nd > 0 {
		v := disk / float64(nd)
		out.Disk = &v
	}
	if nu > 0 {
		v := int(duty/float64(nu) + .5)
		out.Duty = &v
	}
	if nt > 0 {
		v := int(target/float64(nt) + .5)
		out.Target = &v
	}
	if nr > 0 {
		v := int(rpm/float64(nr) + .5)
		out.RPM = &v
	}
	return out
}
