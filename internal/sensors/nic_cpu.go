package sensors

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// nicTemps maps a network interface to the highest temperature of the hwmon chip of its network card (in °C), where the driver
// has one (Aquantia/atlantic, Realtek r8169 and others; many Intel cards have none). The hwmon device's net/ directory names the interface.
func (r Reader) nicTemps() map[string]float64 {
	out := map[string]float64{}
	dirs, _ := filepath.Glob(filepath.Join(r.Sys, "class/hwmon/hwmon*"))
	for _, d := range dirs {
		nets, _ := filepath.Glob(filepath.Join(d, "device/net/*"))
		if len(nets) == 0 {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(d, "temp*_input"))
		best, ok := 0.0, false
		for _, f := range files {
			// a sensor that is not wired reports nonsense (-128 and the like)
			if v, err := strconv.ParseFloat(read(f), 64); err == nil && v/1000 >= -10 && v/1000 <= 125 && (!ok || v/1000 > best) {
				best, ok = v/1000, true
			}
		}
		if !ok {
			continue
		}
		for _, n := range nets {
			out[filepath.Base(n)] = best
		}
	}
	return out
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
