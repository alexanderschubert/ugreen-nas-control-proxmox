package server

import (
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/config"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/history"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
)

// SampleInterval is how often the service records a sample; 8640 samples are 24 hours.
const SampleInterval = 10 * time.Second

// Capacity is the number of samples kept.
const Capacity = 8640

// Sample takes one measurement for the history: temperatures, the fan and what the curve asks for.
func Sample(src Source, c config.Config, now time.Time) history.Sample {
	st := snapshot(src, c, false)
	s := history.Sample{T: now.Unix(), CPU: st.CPUC}
	hot := ""
	for _, d := range st.Disks {
		if d.TempC != nil && (s.Disk == nil || *d.TempC > *s.Disk) {
			t := *d.TempC
			s.Disk, hot = &t, driveKind(d)+":"+d.Dev
		}
	}
	if m := st.Monitor; m != nil {
		for _, f := range m.Fans { // the first confirmed header that turns: the case fan
			if f.Confirmed && f.RPM > 0 && s.RPM == nil {
				rpm := f.RPM
				s.RPM, s.Duty = &rpm, f.DutyPct
			}
		}
	}
	if s.RPM == nil && len(st.Fans) > 0 {
		rpm := st.Fans[0].RPM
		s.RPM = &rpm
		if st.Fans[0].PWM != nil {
			d := int(float64(*st.Fans[0].PWM)*100/255 + .5)
			s.Duty = &d
		}
	}
	if st.Fan.TargetPct != nil {
		t := int(*st.Fan.TargetPct + .5)
		s.Target = &t
	}
	switch r := st.Fan.Reason; {
	case strings.HasPrefix(r, "BIOS mode"):
		s.Driver = "bios" // the plugin does not regulate: the BIOS drives the fan
	case strings.Contains(r, "limit") || strings.Contains(r, "unreadable"):
		s.Driver = "emergency"
	case strings.Contains(r, "hottest disk"):
		s.Driver = "disk"
		if hot != "" {
			s.Driver = hot
		}
	case strings.Contains(r, "CPU"):
		s.Driver = "cpu"
	}
	return s
}

// driveKind says what kind of drive it is, for the history: nvme, hdd or ssd.
func driveKind(d sensors.Disk) string {
	switch {
	case strings.HasPrefix(d.Dev, "nvme"):
		return "nvme"
	case d.Rotary:
		return "hdd"
	}
	return "ssd"
}

// DemoHistory fills a recorder with a day of invented values that look like a quiet NAS.
func DemoHistory(r *history.Recorder, now time.Time) {
	for t := now.Add(-24 * time.Hour); t.Before(now); t = t.Add(SampleInterval) {
		h := float64(t.Unix()) / 3600
		cpu := 43 + 6*math.Sin(h*1.3) + 9*math.Max(0, math.Sin(h*0.45)-0.6)*2.5
		disk := 41 + 7*math.Sin(h*0.55+1)
		duty := int(math.Min(100, math.Max(25, (math.Max(cpu, disk)-30)*2.2)) + .5)
		rpm := int(300 + float64(duty)*11.2)
		d := history.Sample{T: t.Unix(), CPU: &cpu, Disk: &disk, Duty: &duty, RPM: &rpm, Target: &duty, Driver: "cpu"}
		if disk > cpu { // the curve follows the hotter of the two
			d.Driver = "hdd:sda"
			if int(h)%3 == 0 { // the demo has the other kinds now and then too
				d.Driver = "ssd:sdb"
			} else if int(h)%3 == 1 {
				d.Driver = "nvme:nvme0n1"
			}
		}
		if t.Before(now.Add(-21 * time.Hour)) { // the first hours of the invented day the BIOS drove the fan
			d.Driver, d.Target = "bios", nil
		}
		r.Add(d)
	}
}

func (o Options) historyHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		win := time.Hour
		if r.URL.Query().Get("range") == "24h" {
			win = 24 * time.Hour
		}
		if o.History == nil {
			write(w, http.StatusOK, history.Result{Samples: []history.Sample{}})
			return
		}
		points := 360 // 10 s steps for the hour
		if win > time.Hour {
			points = 1440 // 60 s steps for the day
		}
		write(w, http.StatusOK, o.History.Query(win, time.Now(), points))
	}
}

// FanEmergency says whether the fans are held at full speed by an emergency (a limit reached, or the CPU temperature unreadable) and why.
func FanEmergency(src Source, c config.Config) (bool, string) {
	st := snapshot(src, c, false)
	return st.Fan.Emergency, st.Fan.Reason
}
