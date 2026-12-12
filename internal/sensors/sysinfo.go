package sensors

import (
	"path/filepath"
	"strconv"
	"strings"
)

// SysInfo is what the About page shows of the system.
type SysInfo struct {
	OS             string `json:"os,omitempty"`
	Kernel         string `json:"kernel,omitempty"`
	BIOS           string `json:"bios,omitempty"`
	BIOSDate       string `json:"bios_date,omitempty"`
	UptimeS        int64  `json:"uptime_s,omitempty"`
	ProductVersion string `json:"product_version,omitempty"` // of Proxmox Backup Server or Proxmox VE
}

// SysInfo reads the operating system, the kernel, the BIOS, the uptime and the version of the Proxmox product ("pbs" or "pve").
func (r Reader) SysInfo(platform string) SysInfo {
	si := SysInfo{Kernel: read(filepath.Join(r.Proc, "sys/kernel/osrelease")), BIOS: read(filepath.Join(r.Sys, "class/dmi/id/bios_version")), BIOSDate: read(filepath.Join(r.Sys, "class/dmi/id/bios_date"))}
	for _, l := range strings.Split(read(filepath.Join(r.Etc, "os-release")), "\n") {
		if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
			si.OS = strings.Trim(v, `"`)
		}
	}
	if f := strings.Fields(read(filepath.Join(r.Proc, "uptime"))); len(f) > 0 {
		if v, err := strconv.ParseFloat(f[0], 64); err == nil {
			si.UptimeS = int64(v)
		}
	}
	pkg := map[string]string{"pbs": "proxmox-backup-server", "pve": "pve-manager"}[platform]
	if pkg != "" && r.Run != nil {
		if out, err := r.Run("dpkg-query", "-W", "-f=${Version}", pkg); err == nil {
			si.ProductVersion = strings.TrimSpace(string(out))
		}
	}
	return si
}
