package server

import (
	"math"
	"time"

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
