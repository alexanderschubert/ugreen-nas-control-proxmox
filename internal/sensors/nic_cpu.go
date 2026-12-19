package sensors

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// TempReading is one temperature of a chip with the label the driver gives it.
type TempReading struct {
	Label string  `json:"label"`
	C     float64 `json:"c"`
}

// readings reads the plausible temp*_input values of a hwmon directory in °C; a sensor that is not wired reports nonsense (-128 and the like).
func readings(dir string) []TempReading {
	files, _ := filepath.Glob(filepath.Join(dir, "temp*_input"))
	sort.Slice(files, func(i, j int) bool { return tempNo(files[i]) < tempNo(files[j]) })
	var out []TempReading
	for _, f := range files {
		v, err := strconv.ParseFloat(read(f), 64)
		if err != nil || v/1000 < -10 || v/1000 > 125 {
			continue
		}
		label := strings.TrimSuffix(strings.TrimSuffix(read(strings.TrimSuffix(f, "_input")+"_label"), " Temperature"), " temperature")
		out = append(out, TempReading{Label: label, C: v / 1000})
	}
	return out
}

func tempNo(f string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "temp"), "_input"))
	return n
}

func maxOf(rs []TempReading) *float64 {
	var m *float64
	for _, r := range rs {
		if m == nil || r.C > *m {
			v := r.C
			m = &v
		}
	}
	return m
}

// nicReadings maps a network interface to the temperatures of the hwmon chip of its network card, where the driver has one
// (Aquantia/atlantic with PHY and MAC, Realtek r8169 and others; many Intel cards have none). The hwmon device's net/ directory names the interface.
func (r Reader) nicReadings() map[string][]TempReading {
	out := map[string][]TempReading{}
	dirs, _ := filepath.Glob(filepath.Join(r.Sys, "class/hwmon/hwmon*"))
	for _, d := range dirs {
		nets, _ := filepath.Glob(filepath.Join(d, "device/net/*"))
		rs := readings(d)
		if len(nets) == 0 || len(rs) == 0 {
			continue
		}
		for _, n := range nets {
			out[filepath.Base(n)] = rs
		}
	}
	return out
}

// nvmeReadings maps an NVMe controller (nvme0) to its temperatures: Composite and the extra sensors.
func (r Reader) nvmeReadings() map[string][]TempReading {
	out := map[string][]TempReading{}
	dirs, _ := filepath.Glob(filepath.Join(r.Sys, "class/hwmon/hwmon*"))
	for _, d := range dirs {
		if read(filepath.Join(d, "name")) != "nvme" {
			continue
		}
		ctrl := filepath.Base(evalLink(filepath.Join(d, "device")))
		if rs := readings(d); ctrl != "" && len(rs) > 0 {
			out[ctrl] = rs
		}
	}
	return out
}

func evalLink(p string) string {
	if t, err := filepath.EvalSymlinks(p); err == nil {
		return t
	}
	return p
}

// boardTemps are the mainboard (acpitz), the graphics (i915, amdgpu, xe, nouveau) and the name of the CPU chip.
func (r Reader) boardTemps() (cpuChip string, board, gpu *float64, gpuChip string) {
	dirs, _ := filepath.Glob(filepath.Join(r.Sys, "class/hwmon/hwmon*"))
	for _, d := range dirs {
		name := read(filepath.Join(d, "name"))
		switch name {
		case "coretemp", "k10temp", "zenpower":
			cpuChip = name
		case "acpitz":
			if rs := readings(d); board == nil && len(rs) > 0 {
				v := rs[0].C
				board = &v
			}
		case "i915", "xe", "amdgpu", "nouveau":
			if gpu == nil {
				if g := maxOf(readings(d)); g != nil {
					gpu, gpuChip = g, name
				}
			}
		}
	}
	return
}

// coreMax is the hottest of the readings labelled "Core N" of the CPU chip; nil when the chip has no such labels.
func (r Reader) coreMax() *float64 {
	dirs, _ := filepath.Glob(filepath.Join(r.Sys, "class/hwmon/hwmon*"))
	for _, d := range dirs {
		switch read(filepath.Join(d, "name")) {
		case "coretemp", "k10temp", "zenpower":
			var cores []TempReading
			for _, rd := range readings(d) {
				if strings.HasPrefix(rd.Label, "Core ") {
					cores = append(cores, rd)
				}
			}
			return maxOf(cores)
		}
	}
	return nil
}

// CPUInfo is the model name and the number of threads from /proc/cpuinfo.
func (r Reader) CPUInfo() (name string, threads int) {
	b, err := os.ReadFile(filepath.Join(r.Proc, "cpuinfo"))
	if err != nil {
		return "", 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "model name":
			if name == "" {
				name = strings.TrimSpace(v)
			}
		case "processor":
			threads++
		}
	}
	return name, threads
}
