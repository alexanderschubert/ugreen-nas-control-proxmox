package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/panel"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
)

// diagData is everything the support block shows. Nothing in it identifies the owner: no host name, serial number,
// MAC or IP address, no pool or disk names.
type diagData struct {
	Version  string
	Model    string
	Vendor   string
	Platform string
	Info     sensors.SysInfo
	Modules  map[string]bool
	Service  string
	Probe    sensors.Probe
	Chip     string // why the chip could not be opened, empty when it could
	Watchdog *sensors.Watchdog
	PowerOn  *sensors.PowerOn
	Panel    *panel.Buttons
}

var diagModules = []string{"it87", "it87_wdt", "i2c_i801", "i2c_dev", "ugreen_leds"}

// renderDiag writes the block as Markdown, to be pasted into a bug report.
func renderDiag(d diagData) string {
	var b strings.Builder
	line := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	or := func(s string) string {
		if s == "" {
			return "–"
		}
		return s
	}
	line("## ugreen-nas-control-proxmox diagnostics")
	line("")
	line("- Version: %s", or(d.Version))
	line("- Model: %s %s", or(d.Vendor), or(d.Model))
	line("- Platform: %s %s", or(d.Platform), d.Info.ProductVersion)
	line("- OS: %s, kernel %s", or(d.Info.OS), or(d.Info.Kernel))
	line("- BIOS: %s (%s)", or(d.Info.BIOS), or(d.Info.BIOSDate))
	line("- Service: %s", or(d.Service))
	var mods []string
	for _, m := range diagModules {
		mods = append(mods, fmt.Sprintf("%s=%v", m, d.Modules[m]))
	}
	line("- Kernel modules loaded: %s", strings.Join(mods, " "))
	line("")
	line("### Checks")
	n := 0
	check := func(f string, a ...any) { n++; line("- "+f, a...) }
	if d.Modules["it87_wdt"] {
		check("the kernel module it87_wdt is loaded: the service reads nothing of the watchdog while it is")
	}
	if d.Modules["it87"] {
		check("the kernel module it87 is loaded: it can drive the fan chip at the same time")
	}
	if d.Probe.LED.Error != "" {
		check("LED controller: %s", d.Probe.LED.Error)
	}
	if d.Chip != "" {
		check("fan chip: %s", d.Chip)
	}
	if d.Watchdog != nil && d.Watchdog.State == "armed" {
		check("the BIOS watchdog is armed (%s): the box resets when nothing feeds it", d.Watchdog.Raw)
	}
	if d.Panel != nil && d.Panel.Error != "" {
		check("front panel: %s", d.Panel.Error)
	}
	if n == 0 {
		line("- none found")
	}
	line("")
	line("### Readings (read only)")
	line("- LED controller: bus %s addr %s chip id %s match=%v", or(d.Probe.LED.Bus), d.Probe.LED.Addr, or(d.Probe.LED.ChipID), d.Probe.LED.Match)
	line("- Super-I/O: %s %s %s", or(d.Probe.SuperIO.Port), or(d.Probe.SuperIO.ChipID), d.Probe.SuperIO.Chip)
	if d.Watchdog != nil {
		line("- Watchdog: %s %s", d.Watchdog.State, d.Watchdog.Raw)
	}
	if d.PowerOn != nil {
		line("- Power on after power loss: %s %s", d.PowerOn.Mode, d.PowerOn.Raw)
	}
	if d.Panel != nil {
		power := held(d.Panel.Power)
		if d.Panel.PowerACPI {
			power = "acpi-button"
		}
		line("- Front panel: power=%s reset=%s %s", power, held(d.Panel.Reset), d.Panel.Raw)
	}
	if d.Probe.SuperIO.Monitor != nil {
		j, _ := json.Marshal(d.Probe.SuperIO.Monitor)
		line("- Fan monitor: `%s`", j)
	}
	return b.String()
}

func held(v *bool) string {
	switch {
	case v == nil:
		return "unreadable"
	case *v:
		return "held"
	}
	return "released"
}

// runDiag reads the machine once and prints the block. It writes nothing but the output.
func runDiag() int {
	r := sensors.System()
	d := diagData{Version: version, Model: r.Model(), Platform: r.Platform(), Modules: map[string]bool{}}
	d.Vendor = strings.TrimSpace(readFile(filepath.Join(r.Sys, "class/dmi/id/sys_vendor")))
	d.Info = r.SysInfo(d.Platform)
	for _, m := range diagModules {
		_, err := os.Stat(filepath.Join(r.Sys, "module", m))
		d.Modules[m] = err == nil
	}
	if out, err := r.Run("systemctl", "is-active", "ugreen-nas-control-proxmox"); err == nil || len(out) > 0 {
		d.Service = strings.TrimSpace(string(out))
	}
	d.Probe = probe(r, true)
	if chip, closeFn, err := openChip(); err != nil {
		d.Chip = err.Error()
	} else {
		defer closeFn()
		w, p := chip.Watchdog(), chip.PowerOn()
		d.Watchdog, d.PowerOn = &w, &p
	}
	if spec := panel.ButtonsFor(d.Model); spec != nil {
		d.Panel = (&panelCache{spec: spec}).Get()
	}
	fmt.Print(renderDiag(d))
	return 0
}

func readFile(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}
