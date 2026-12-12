package sensors

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var ataRe = regexp.MustCompile(`/ata(\d+)/`)

// ATABays maps SATA disks (sda, sdb, ...) to bay numbers: bay n is the disk on the ATA port ataN, as the Unraid plugin assigns bays
// for the models without a special table (bayPortsLoad in its ledctl). A bay without a disk stays empty and does not move the
// others up: a disk alone on ata2 is bay 2. The mapping is the plugin's; a bay test with Identify confirms it per model.
func (r Reader) ATABays() map[string]int {
	out := map[string]int{}
	devs, _ := filepath.Glob(filepath.Join(r.Sys, "block", "*"))
	for _, d := range devs {
		real, err := filepath.EvalSymlinks(d)
		if err != nil {
			continue
		}
		if m := ataRe.FindStringSubmatch(real); m != nil {
			n, _ := strconv.Atoi(m[1])
			out[filepath.Base(d)] = n
		}
	}
	return out
}

// NetLink says whether any physical network port has a link: nil when the machine has no physical port.
// Virtual interfaces (bridges, tap, veth) have no device link and are skipped.
func (r Reader) NetLink() *bool {
	ifs, _ := filepath.Glob(filepath.Join(r.Sys, "class/net/*"))
	phys, up := false, false
	for _, i := range ifs {
		if _, err := os.Stat(filepath.Join(i, "device")); err != nil {
			continue
		}
		phys = true
		if strings.TrimSpace(read(filepath.Join(i, "carrier"))) == "1" || read(filepath.Join(i, "operstate")) == "up" {
			up = true
		}
	}
	if !phys {
		return nil
	}
	return &up
}

// I801Bus is the device path of the SMBus I801 adapter, for example /dev/i2c-0, or "" when there is none.
func (r Reader) I801Bus() string {
	dirs, _ := filepath.Glob(filepath.Join(r.Sys, "class/i2c-dev/i2c-*"))
	for _, d := range dirs {
		if strings.Contains(read(filepath.Join(d, "name")), "SMBus I801") {
			return filepath.Join(r.Dev, filepath.Base(d))
		}
	}
	return ""
}

// SystemVersion is the DMI system version, used to choose the LED frame order.
func (r Reader) SystemVersion() string {
	return read(filepath.Join(r.Sys, "class/dmi/id/product_version"))
}
