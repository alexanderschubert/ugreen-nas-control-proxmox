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
type Demo struct {
	Start time.Time
	// State is the model and product shown; nil: the DXP2800 on Proxmox Backup Server.
	State *DemoState
}

func (d Demo) current() (DemoModel, string) {
	if d.State == nil {
		m, _ := demoModel(DefaultDemoModel)
		return m, "pbs"
	}
	return d.State.Get()
}

func (d Demo) wave(base, amp, period float64) float64 {
	return base + amp*math.Sin(time.Since(d.Start).Seconds()/period)
}

func (d Demo) Model() string { m, _ := d.current(); return m.DMI }

func (d Demo) CPUTemp() *float64 { v := math.Round(d.wave(52, 8, 20)); return &v }

func (d Demo) Fans() []sensors.Fan {
	pwm := 96
	return []sensors.Fan{{Chip: "demo", Name: "fan1", RPM: int(d.wave(1180, 80, 15)), PWM: &pwm}}
}

func (d Demo) Disks() []sensors.Disk {
	var out []sensors.Disk
	for _, b := range d.Hardware().Bays {
		if !b.Present {
			continue
		}
		out = append(out, sensors.Disk{Dev: b.Device, Model: b.Model, Serial: b.Serial, Size: fmt.Sprintf("%.1fT", float64(b.SizeBytes)/(1<<40)), SizeBytes: b.SizeBytes, Rotary: b.HDD, TempC: b.Temp, Standby: b.Standby})
	}
	return out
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

// bayLEDs are the names of the LEDs of the present bays of the model.
func (d Demo) bayLEDs() []string {
	var out []string
	for _, b := range d.Hardware().Bays {
		if b.Present {
			out = append(out, fmt.Sprintf("disk%d", b.Bay))
		}
	}
	return out
}

func (d Demo) LED() *led.Status {
	m, _ := d.current()
	if m.LED == "none" {
		return nil
	}
	st := &led.Status{Enabled: true, Mode: "status", Looks: map[string]string{"power": "#ffffff static", "netdev": "#2f7fd1 static"}, Identify: map[string]int{}}
	if m.LED == "bays" {
		for _, b := range d.Hardware().Bays {
			if b.Present {
				colour := "#2e9d4f"
				if b.Standby {
					colour = "#e0a000"
				}
				st.Looks[fmt.Sprintf("disk%d", b.Bay)] = colour + " static"
			}
		}
	}
	demoIdent.Range(func(k, v any) bool {
		if left := int((time.Until(v.(time.Time)) + time.Second - 1) / time.Second); left > 0 {
			if _, ok := st.Looks[k.(string)]; ok {
				st.Identify[k.(string)] = left
				st.Looks[k.(string)] = "#ffffff blink"
			}
		}
		return true
	})
	return st
}

func (d Demo) Identify(name string, on bool) error {
	ok := false
	for _, n := range d.bayLEDs() {
		ok = ok || n == name
	}
	if !ok {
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

// Hardware is the sample hardware of the model of the catalogue, with the details the pages show (serial numbers, sensor readings).
func (d Demo) Hardware() *sensors.Hardware {
	m, _ := d.current()
	t := func(v float64) *float64 { return &v }
	hw := m.Hardware
	hw.CPU, hw.CPUChip, hw.BoardC, hw.GPUC, hw.GPUChip = m.CPU, "coretemp", t(29), t(51), "i915"
	// A model without bays (the DXP480T Plus) has empty lists, not null: the page reads their length.
	hw.Bays = append([]sensors.Bay{}, m.Hardware.Bays...)
	for i := range hw.Bays {
		if hw.Bays[i].Present {
			hw.Bays[i].AtaPort = hw.Bays[i].Bay
			hw.Bays[i].Serial = fmt.Sprintf("ZW6%02dX9Y", 24+hw.Bays[i].Bay)
		}
	}
	hw.Net = append([]sensors.NetPort{}, m.Hardware.Net...)
	for i := range hw.Net {
		if hw.Net[i].Link {
			hw.Net[i].TempC = t(67)
			hw.Net[i].Temps = []sensors.TempReading{{Label: "PHY", C: 67}, {Label: "MAC", C: 66}}
		}
	}
	hw.NVMe = append([]sensors.NVMe{}, m.Hardware.NVMe...)
	for i := range hw.NVMe {
		if hw.NVMe[i].Temp != nil {
			hw.NVMe[i].Readings = []sensors.TempReading{{Label: "Composite", C: *hw.NVMe[i].Temp}}
		}
	}
	hw.Memory = append([]sensors.Dimm{}, m.Hardware.Memory...)
	return &hw
}

func (d Demo) Platform() string { _, p := d.current(); return p }

func (d Demo) Info() sensors.SysInfo {
	_, p := d.current()
	version := "4.2.15"
	if p == "pve" {
		version = "9.1.2"
	}
	return sensors.SysInfo{OS: "Debian GNU/Linux 13 (trixie)", Kernel: "7.0.14-11-pve", BIOS: "EM_DXP2800_V1.0.26", BIOSDate: "01/02/2025", UptimeS: int64(time.Since(d.Start).Seconds()) + 4*86400 + 15*3600, ProductVersion: version}
}
