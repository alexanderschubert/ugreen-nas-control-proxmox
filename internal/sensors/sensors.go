// Package sensors reads what the prototype shows: DMI model, CPU and disk temperatures, fan chip files
// and whether the LED controller could be reached over I2C. It only reads; nothing is written to hardware.
package sensors

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/hw"
)

// Reader reads from the given roots, so tests can point it at a fake tree.
type Reader struct {
	Etc  string // /etc
	Sys  string // /sys
	Dev  string // /dev
	Proc string // /proc
	Run  func(name string, args ...string) ([]byte, error)
	// ReadWord reads an SMBus word; nil where that is not available.
	ReadWord func(dev string, addr, cmd uint8) (uint16, error)
}

// System is the Reader for the real machine.
func System() Reader {
	return Reader{Etc: "/etc", Sys: "/sys", Dev: "/dev", Proc: "/proc", Run: func(n string, a ...string) ([]byte, error) {
		return exec.Command(n, a...).Output()
	}, ReadWord: hw.SMBusReadWord}
}

func read(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Model is the DMI product name, for example "DXP4800 GT".
func (r Reader) Model() string { return read(filepath.Join(r.Sys, "class/dmi/id/product_name")) }

// CPUTemp is the highest temperature of the CPU hwmon (coretemp, k10temp, zenpower) in °C.
func (r Reader) CPUTemp() *float64 {
	dirs, _ := filepath.Glob(filepath.Join(r.Sys, "class/hwmon/hwmon*"))
	for _, d := range dirs {
		switch read(filepath.Join(d, "name")) {
		case "coretemp", "k10temp", "zenpower":
			files, _ := filepath.Glob(filepath.Join(d, "temp*_input"))
			best, ok := 0.0, false
			for _, f := range files {
				if v, err := strconv.ParseFloat(read(f), 64); err == nil && v/1000 > best {
					best, ok = v/1000, true
				}
			}
			if ok {
				return &best
			}
		}
	}
	return nil
}

// Fan is one fan input of a hwmon chip (it87 and others); the prototype only lists them.
type Fan struct {
	Chip string `json:"chip"`
	Name string `json:"name"`
	RPM  int    `json:"rpm"`
	PWM  *int   `json:"pwm,omitempty"`
}

// Fans lists fan*_input files with their pwm* value when present.
func (r Reader) Fans() []Fan {
	out := []Fan{}
	dirs, _ := filepath.Glob(filepath.Join(r.Sys, "class/hwmon/hwmon*"))
	sort.Strings(dirs)
	for _, d := range dirs {
		chip := read(filepath.Join(d, "name"))
		files, _ := filepath.Glob(filepath.Join(d, "fan*_input"))
		sort.Strings(files)
		for _, f := range files {
			n := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "fan"), "_input")
			rpm, err := strconv.Atoi(read(f))
			if err != nil {
				continue
			}
			fan := Fan{Chip: chip, Name: "fan" + n, RPM: rpm}
			if v, err := strconv.Atoi(read(filepath.Join(d, "pwm"+n))); err == nil {
				fan.PWM = &v
			}
			out = append(out, fan)
		}
	}
	return out
}

// Disk is one block device with its temperature.
type Disk struct {
	Dev       string   `json:"dev"`
	Model     string   `json:"model"`
	Serial    string   `json:"serial,omitempty"`
	Size      string   `json:"size"`
	SizeBytes int64    `json:"size_bytes"`
	Rotary    bool     `json:"hdd"`
	TempC     *float64 `json:"temp_c"`
	Standby   bool     `json:"standby"`
	// Smart is "" for a drive that is fine or was not read (asleep), "warn" for sectors that were reallocated, are pending or cannot be
	// corrected (or an NVMe drive with media errors) and "fail" when the drive says it is failing.
	Smart string `json:"smart,omitempty"`
}

// Key names the drive in the settings: its serial number, else its device name. A device name can change between boots,
// a serial number does not.
func (d Disk) Key() string {
	if d.Serial != "" {
		return d.Serial
	}
	return d.Dev
}

// IsNVMe reports whether the drive is an NVMe SSD, which runs warmer than a hard disk.
func (d Disk) IsNVMe() bool { return strings.HasPrefix(d.Dev, "nvme") }

// HottestDisk is the highest temperature of the drives that count: a key in skip leaves a drive out, and an NVMe SSD
// counts nvmeOffset degrees cooler because it runs warmer than a hard disk. nil when no counted drive reports one.
func HottestDisk(disks []Disk, skip []string, nvmeOffset int) *float64 {
	var hot *float64
	for _, d := range disks {
		if d.TempC == nil || slices.Contains(skip, d.Key()) {
			continue
		}
		t := *d.TempC
		if d.IsNVMe() {
			t -= float64(nvmeOffset)
		}
		if hot == nil || t > *hot {
			hot = &t
		}
	}
	return hot
}

// Disks lists physical disks with lsblk and asks smartctl for the temperature without waking a sleeping drive
// (-n standby). A missing tool shows as a disk without temperature.
func (r Reader) Disks() []Disk {
	b, err := r.Run("lsblk", "-J", "-b", "-d", "-o", "NAME,MODEL,SERIAL,SIZE,ROTA,TYPE")
	if err != nil {
		return []Disk{}
	}
	var doc struct {
		Blockdevices []struct {
			Name   string `json:"name"`
			Model  string `json:"model"`
			Serial string `json:"serial"`
			Size   any    `json:"size"`
			Rota   any    `json:"rota"`
			Type   string `json:"type"`
		} `json:"blockdevices"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return []Disk{}
	}
	out := []Disk{}
	for _, d := range doc.Blockdevices {
		if d.Type != "disk" {
			continue
		}
		bytes := sizeBytes(d.Size)
		disk := Disk{Dev: d.Name, Model: strings.TrimSpace(d.Model), Serial: strings.TrimSpace(d.Serial), Size: humanSize(bytes), SizeBytes: bytes, Rotary: d.Rota == true || d.Rota == "1" || d.Rota == float64(1)}
		o, _ := r.Run("smartctl", "-n", "standby", "-j", "-H", "-A", "/dev/"+d.Name)
		if strings.Contains(string(o), "STANDBY") {
			disk.Standby = true
		} else {
			var s struct {
				Temperature struct {
					Current float64 `json:"current"`
				} `json:"temperature"`
			}
			if json.Unmarshal(o, &s) == nil && s.Temperature.Current > 0 {
				t := s.Temperature.Current
				disk.TempC = &t
			}
			disk.Smart = SmartState(o)
		}
		out = append(out, disk)
	}
	return out
}

// LEDs says what is needed before the LED controller can be written: the i2c-dev module and /dev/i2c-N.
type LEDs struct {
	I2CDevModule bool     `json:"i2c_dev_module"`
	Buses        []string `json:"i2c_buses"`
	Note         string   `json:"note"`
}

// LEDs only checks; writing is not part of the prototype.
func (r Reader) LEDs() LEDs {
	l := LEDs{Note: "read only: no LED frame is sent", Buses: []string{}}
	// i2c-dev can be a module or built into the kernel (then it is not in /proc/modules); the class directory shows both.
	l.I2CDevModule = strings.Contains(read(filepath.Join(r.Proc, "modules")), "i2c_dev")
	if _, err := os.Stat(filepath.Join(r.Sys, "class/i2c-dev")); err == nil {
		l.I2CDevModule = true
	}
	buses, _ := filepath.Glob(filepath.Join(r.Dev, "i2c-*"))
	for _, b := range buses {
		l.Buses = append(l.Buses, filepath.Base(b))
	}
	sort.Strings(l.Buses)
	return l
}

// sizeBytes reads the size lsblk -b prints: a number, or a string in older versions.
func sizeBytes(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	}
	return 0
}

// humanSize prints bytes as lsblk would: 7.3T, 465.8G.
func humanSize(b int64) string {
	if b <= 0 {
		return ""
	}
	f, unit := float64(b), "B"
	for _, u := range []string{"K", "M", "G", "T", "P"} {
		if f < 1024 {
			break
		}
		f /= 1024
		unit = u
	}
	return strconv.FormatFloat(f, 'f', 1, 64) + unit
}

// SmartState reads the JSON of `smartctl -j -H -A`: "fail" when the drive's own health test failed (or an NVMe drive has a critical
// warning), "warn" for reallocated (5), pending (197) or uncorrectable (198) sectors or NVMe media errors, "" otherwise or when the
// output says nothing.
func SmartState(out []byte) string {
	var d struct {
		Status *struct {
			Passed bool `json:"passed"`
		} `json:"smart_status"`
		ATA struct {
			Table []struct {
				ID  int `json:"id"`
				Raw struct {
					Value int64 `json:"value"`
				} `json:"raw"`
			} `json:"table"`
		} `json:"ata_smart_attributes"`
		NVMe *struct {
			CriticalWarning int   `json:"critical_warning"`
			MediaErrors     int64 `json:"media_errors"`
		} `json:"nvme_smart_health_information_log"`
	}
	if json.Unmarshal(out, &d) != nil {
		return ""
	}
	if d.Status != nil && !d.Status.Passed {
		return "fail"
	}
	if d.NVMe != nil {
		switch {
		case d.NVMe.CriticalWarning != 0:
			return "fail"
		case d.NVMe.MediaErrors > 0:
			return "warn"
		}
	}
	for _, a := range d.ATA.Table {
		if (a.ID == 5 || a.ID == 197 || a.ID == 198) && a.Raw.Value > 0 {
			return "warn"
		}
	}
	return ""
}
