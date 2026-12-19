package main

import (
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/config"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/server"
)

// What the broker gets on the topic state, as JSON. Temperatures are always °C, whatever unit the page shows.
type mqttFan struct {
	Name string `json:"name"`
	RPM  int    `json:"rpm"`
	Pct  *int   `json:"pct,omitempty"`
}

type mqttBay struct {
	Bay       int      `json:"bay"`
	Present   bool     `json:"present"`
	Device    string   `json:"device,omitempty"`
	Model     string   `json:"model,omitempty"`
	SizeBytes int64    `json:"size_bytes,omitempty"`
	TempC     *float64 `json:"temp_c"`
	Standby   bool     `json:"standby"`
	Smart     string   `json:"smart,omitempty"` // warn or fail
	ZFS       string   `json:"zfs,omitempty"`   // scrub, resilver or fault
}

type mqttNVMe struct {
	Slot  string   `json:"slot"`
	Model string   `json:"model"`
	TempC *float64 `json:"temp_c"`
}

type mqttNet struct {
	Name      string `json:"name"`
	Link      bool   `json:"link"`
	SpeedMbit int    `json:"speed_mbit"`
}

type mqttJobs struct {
	Running bool `json:"running"`
	Failed  bool `json:"failed"`
}

// mqttAlarm has a code for a display to translate: cpu_hot, cpu_unreadable, disk_hot or nvme_hot.
type mqttAlarm struct {
	Code  string  `json:"code"`
	Value float64 `json:"value,omitempty"`
	Limit float64 `json:"limit,omitempty"`
}

type mqttState struct {
	Time     string      `json:"time"`
	Model    string      `json:"model"`
	Platform string      `json:"platform"`
	Version  string      `json:"version"`
	UptimeS  int64       `json:"uptime_s"`
	Mode     string      `json:"mode"`
	Control  bool        `json:"control"` // the service drives the fan
	CPUC     *float64    `json:"cpu_c"`
	BoardC   *float64    `json:"board_c,omitempty"`
	Fans     []mqttFan   `json:"fans"`
	Bays     []mqttBay   `json:"bays"`
	NVMe     []mqttNVMe  `json:"nvme"`
	Net      []mqttNet   `json:"net"`
	Jobs     mqttJobs    `json:"jobs"`
	Alarms   []mqttAlarm `json:"alarms"`
}

// nvmeHotC is the temperature from which an SSD counts as hot, as on the pages.
const nvmeHotC = 75

// buildMQTTState collects what the pages show into one object. extra (ZFS and tasks) may be nil.
func buildMQTTState(src server.Source, cfg config.Config, version string, extra *poolJobCache, now time.Time) mqttState {
	hw := src.Hardware()
	info := src.Info()
	st := mqttState{Time: now.Format(time.RFC3339), Model: src.Model(), Platform: src.Platform(), Version: version, UptimeS: info.UptimeS, Mode: cfg.Mode,
		CPUC: src.CPUTemp(), Fans: []mqttFan{}, Bays: []mqttBay{}, NVMe: []mqttNVMe{}, Net: []mqttNet{}, Alarms: []mqttAlarm{}}
	if c := src.Control(); c != nil {
		st.Control = c.Active
	}
	for _, f := range src.Fans() {
		fan := mqttFan{Name: f.Name, RPM: f.RPM}
		if f.PWM != nil {
			p := *f.PWM * 100 / 255
			fan.Pct = &p
		}
		st.Fans = append(st.Fans, fan)
	}
	smart := map[string]string{}
	for _, d := range src.Disks() {
		smart[d.Dev] = d.Smart
	}
	var hottest *float64
	if hw != nil {
		st.BoardC = hw.BoardC
		for _, b := range hw.Bays {
			bay := mqttBay{Bay: b.Bay, Present: b.Present, Device: b.Device, Model: b.Model, SizeBytes: b.SizeBytes, TempC: b.Temp, Standby: b.Standby, Smart: smart[b.Device]}
			if b.Present {
				bay.ZFS = extra.Pool(b.Device)
				if b.Temp != nil && (hottest == nil || *b.Temp > *hottest) {
					t := *b.Temp
					hottest = &t
				}
			}
			st.Bays = append(st.Bays, bay)
		}
		for _, n := range hw.NVMe {
			st.NVMe = append(st.NVMe, mqttNVMe{Slot: n.Slot, Model: n.Model, TempC: n.Temp})
			if n.Temp != nil && *n.Temp >= nvmeHotC {
				st.Alarms = append(st.Alarms, mqttAlarm{Code: "nvme_hot", Value: *n.Temp, Limit: nvmeHotC})
			}
		}
		for _, p := range hw.Net {
			st.Net = append(st.Net, mqttNet{Name: p.Name, Link: p.Link, SpeedMbit: p.SpeedMbit})
		}
	}
	j := extra.Jobs()
	st.Jobs = mqttJobs{Running: j.Running, Failed: j.Failed}
	switch {
	case st.CPUC == nil:
		st.Alarms = append(st.Alarms, mqttAlarm{Code: "cpu_unreadable"})
	case *st.CPUC >= float64(cfg.Limits.CPU):
		st.Alarms = append(st.Alarms, mqttAlarm{Code: "cpu_hot", Value: *st.CPUC, Limit: float64(cfg.Limits.CPU)})
	}
	if hottest != nil && *hottest >= float64(cfg.Limits.Disk) {
		st.Alarms = append(st.Alarms, mqttAlarm{Code: "disk_hot", Value: *hottest, Limit: float64(cfg.Limits.Disk)})
	}
	return st
}
