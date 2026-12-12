package server

import (
	"math"
	"time"

	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/control"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/led"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/sensors"
)

// Demo is a Source with made-up numbers that move a little, for trying the page on any machine.
type Demo struct{ Start time.Time }

func (d Demo) wave(base, amp, period float64) float64 {
	return base + amp*math.Sin(time.Since(d.Start).Seconds()/period)
}

func (d Demo) Model() string { return "DXP4800 GT" }

func (d Demo) CPUTemp() *float64 { v := math.Round(d.wave(52, 8, 20)); return &v }

func (d Demo) Fans() []sensors.Fan {
	pwm := 96
	return []sensors.Fan{{Chip: "demo", Name: "fan1", RPM: int(d.wave(1180, 80, 15)), PWM: &pwm}}
}

func (d Demo) Disks() []sensors.Disk {
	t := func(v float64) *float64 { return &v }
	return []sensors.Disk{
		{Dev: "sda", Model: "ST8000VN004", Size: "7.3T", Rotary: true, TempC: t(36)},
		{Dev: "sdb", Model: "ST8000VN004", Size: "7.3T", Rotary: true, TempC: t(47)},
		{Dev: "sdc", Model: "ST8000VN004", Size: "7.3T", Rotary: true, Standby: true},
		{Dev: "sdd", Model: "Samsung SSD 870 EVO 4TB", Size: "3.6T", TempC: t(33)},
	}
}

func (d Demo) LEDs() sensors.LEDs {
	return sensors.LEDs{I2CDevModule: true, Buses: []string{"i2c-0", "i2c-1"}, Note: "demo data"}
}

func (d Demo) Probe() sensors.Probe {
	return sensors.Probe{
		LED:     sensors.LEDProbe{Bus: "i2c-0", Addr: "0x3a", ChipID: "0xc5b2", Match: true},
		SuperIO: sensors.SuperIOProbe{Checked: true, Port: "0x2e", ChipID: "0x8613", Chip: "IT8613E"},
	}
}

func (d Demo) Monitor() *sensors.Monitor {
	auto, manual := true, false
	pct := func(v float64) *int { i := int(v); return &i }
	return &sensors.Monitor{Base: "0x0a30", VendorOK: true, Fans: []sensors.FanReading{
		{Header: 1, Confirmed: false, DutyPct: pct(50), Auto: &manual},
		{Header: 2, Confirmed: true, DutyPct: pct(31), Auto: &auto},
		{Header: 3, RPM: int(d.wave(840, 40, 12)), Confirmed: true, DutyPct: pct(d.wave(23, 3, 12)), Auto: &auto},
		{Header: 4, Confirmed: true, DutyPct: pct(49), Auto: &manual},
		{Header: 5, Note: "no PWM output known"},
	}, Temps: []*int{pct(32), pct(16), pct(38)}}
}

func (d Demo) Control() *control.Status {
	t, a := 34, 34
	return &control.Status{Enabled: true, Active: true, TargetPct: &t, AppliedPct: &a, Reason: "curve follows the CPU"}
}

func (d Demo) LED() *led.Status {
	return &led.Status{Enabled: true, Mode: "status", Looks: map[string]string{
		"power": "#ffffff static", "netdev": "#2f7fd1 static", "disk1": "#2e9d4f static", "disk2": "#e0a000 static"}}
}
