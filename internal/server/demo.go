package server

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/control"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/led"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
)

// Demo is a Source with made-up numbers that move a little, for trying the page on any machine.
type Demo struct{ Start time.Time }

func (d Demo) wave(base, amp, period float64) float64 {
	return base + amp*math.Sin(time.Since(d.Start).Seconds()/period)
}

func (d Demo) Model() string { return "DXP2800" }

func (d Demo) CPUTemp() *float64 { v := math.Round(d.wave(52, 8, 20)); return &v }

func (d Demo) Fans() []sensors.Fan {
	pwm := 96
	return []sensors.Fan{{Chip: "demo", Name: "fan1", RPM: int(d.wave(1180, 80, 15)), PWM: &pwm}}
}

func (d Demo) Disks() []sensors.Disk {
	t := func(v float64) *float64 { return &v }
	return []sensors.Disk{
		{Dev: "sda", Model: "ST8000VN004", Serial: "ZW624X9Y", Size: "7.3T", Rotary: true, TempC: t(36)},
		{Dev: "sdb", Model: "ST8000VN004", Serial: "ZW628KBL", Size: "7.3T", Rotary: true, TempC: t(47)},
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

var demoIdent sync.Map // bay LED to the moment its identify blink ends

func (d Demo) LED() *led.Status {
	st := &led.Status{Enabled: true, Mode: "status", Looks: map[string]string{
		"power": "#ffffff static", "netdev": "#2f7fd1 static", "disk1": "#2e9d4f static", "disk2": "#e0a000 static"}, Identify: map[string]int{}}
	demoIdent.Range(func(k, v any) bool {
		if left := int((time.Until(v.(time.Time)) + time.Second - 1) / time.Second); left > 0 {
			st.Identify[k.(string)] = left
			st.Looks[k.(string)] = "#ffffff blink"
		}
		return true
	})
	return st
}

func (d Demo) Identify(name string, on bool) error {
	if name != "disk1" && name != "disk2" {
		return fmt.Errorf("%q is not a bay LED", name)
	}
	if on {
		demoIdent.Store(name, time.Now().Add(led.IdentifyFor))
	} else {
		demoIdent.Delete(name)
	}
	return nil
}

func (d Demo) ShutdownTest() error { return nil }

func (d Demo) Hardware() *sensors.Hardware {
	t := func(v float64) *float64 { return &v }
	return &sensors.Hardware{Model: "DXP2800", CPU: "Intel(R) N100", Threads: 4, CPUChip: "coretemp", BoardC: t(29), GPUC: t(51), GPUChip: "i915",
		Bays: []sensors.Bay{
			{Bay: 1, AtaPort: 1, Present: true, Device: "sda", Model: "ST8000VN004", Serial: "ZW624X9Y", SizeBytes: 8e12, HDD: true, ID: "sda", Temp: t(36)},
			{Bay: 2, AtaPort: 2, Present: true, Device: "sdb", Model: "ST8000VN004", Serial: "ZW628KBL", SizeBytes: 8e12, HDD: true, ID: "sdb", Standby: true},
		},
		Net: []sensors.NetPort{{Name: "eno1", Link: true, SpeedMbit: 2500, TempC: t(67), Temps: []sensors.TempReading{{Label: "PHY", C: 67}, {Label: "MAC", C: 66}}}},
		NVMe: []sensors.NVMe{
			{ID: "nvme0n1", Model: "Samsung SSD 990 PRO 2TB", Slot: "m2-1", SizeBytes: 2e12, Temp: t(44), Readings: []sensors.TempReading{{Label: "Composite", C: 44}}},
			{ID: "nvme1n1", Model: "WD Red SN700 1000GB", Slot: "m2-2", SizeBytes: 1e12, Temp: t(38), Readings: []sensors.TempReading{{Label: "Composite", C: 38}, {Label: "Sensor 1", C: 65}, {Label: "Sensor 2", C: 41}}},
		},
		Memory: []sensors.Dimm{{SizeMB: 32768, Type: "DDR5", SpeedMT: 4800, ConfiguredMT: 4800, Manufacturer: "Micron", PartNumber: "CT32G56C46S5"}},
	}
}

func (d Demo) Platform() string { return "pbs" }

func (d Demo) Info() sensors.SysInfo {
	return sensors.SysInfo{OS: "Debian GNU/Linux 13 (trixie)", Kernel: "7.0.14-11-pve", BIOS: "EM_DXP2800_V1.0.26", BIOSDate: "01/02/2025", UptimeS: int64(time.Since(d.Start).Seconds()) + 4*86400 + 15*3600, ProductVersion: "4.2.15"}
}
