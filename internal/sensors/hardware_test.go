package sensors

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dimmStruct builds a type 17 structure (SMBIOS 3.x, 0x22 bytes formatted) followed by its strings.
func dimmStruct(sizeMB uint16, memType byte, speed, configured uint16, manufacturerIdx byte, strs ...string) []byte {
	b := make([]byte, 0x22)
	b[0], b[1] = 17, 0x22
	binary.LittleEndian.PutUint16(b[12:], sizeMB)
	b[18] = memType
	binary.LittleEndian.PutUint16(b[21:], speed)
	b[23] = manufacturerIdx
	binary.LittleEndian.PutUint16(b[32:], configured)
	for _, s := range strs {
		b = append(b, []byte(s)...)
		b = append(b, 0)
	}
	return append(b, 0)
}

func TestParseDimm(t *testing.T) {
	d, ok := parseDimm(dimmStruct(16384, 0x22, 4800, 4800, 2, "DIMM A", "Micron Technology"))
	if !ok || d.SizeMB != 16384 || d.Type != "DDR5" || d.SpeedMT != 4800 || d.ConfiguredMT != 4800 || d.Manufacturer != "Micron Technology" {
		t.Errorf("dimm %+v ok=%v", d, ok)
	}
	if e, _ := parseDimm(dimmStruct(0, 0x02, 0, 0, 0, "DIMM B")); e.SizeMB != 0 || e.Type != "" {
		t.Errorf("an empty slot: %+v", e)
	}
	// extended size: 0x7fff in the size field, the real size in MB at offset 28
	big := dimmStruct(0x7fff, 0x22, 5600, 5600, 0, "X")
	binary.LittleEndian.PutUint32(big[28:], 65536)
	if d, _ := parseDimm(big); d.SizeMB != 65536 {
		t.Errorf("extended size %+v", d)
	}
	// a 32 GB module cannot use the 16-bit field (bit 15 means KB units): the BIOS writes 0x7fff and the size at offset 28
	if d, _ := parseDimm(dimmStruct(0x8000, 0x22, 1, 1, 0)); d.SizeMB != 0 {
		t.Errorf("bit 15 set without 0x7fff means KB units: %+v", d)
	}
	if _, ok := parseDimm([]byte{17, 4}); ok {
		t.Error("a short structure must be refused")
	}
	if _, ok := parseDimm(dimmStruct(1, 0x22, 1, 1, 0)[:0x10]); ok {
		t.Error("a truncated structure must be refused")
	}
}

func TestMemoryAndNetPorts(t *testing.T) {
	root := t.TempDir()
	sys := filepath.Join(root, "sys")
	raw := filepath.Join(sys, "firmware/dmi/entries/17-0")
	os.MkdirAll(raw, 0o755)
	os.WriteFile(filepath.Join(raw, "raw"), dimmStruct(16384, 0x1A, 3200, 3200, 1, "Micron"), 0o644)
	if m := (Reader{Sys: sys}).Memory(); len(m) != 1 || m[0].Type != "DDR4" || m[0].Manufacturer != "Micron" {
		t.Errorf("memory %+v", m)
	}
	mk := func(name string, phys bool, carrier, speed string) {
		d := filepath.Join(sys, "class/net", name)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "carrier"), []byte(carrier), 0o644)
		os.WriteFile(filepath.Join(d, "speed"), []byte(speed), 0o644)
		if phys {
			os.MkdirAll(filepath.Join(d, "device"), 0o755)
		}
	}
	mk("vmbr0", false, "1\n", "10000\n")
	mk("eno2", true, "0\n", "-1\n")
	mk("eno1", true, "1\n", "2500\n")
	n := (Reader{Sys: sys}).NetPorts()
	if len(n) != 2 || n[0].Name != "eno1" || !n[0].Link || n[0].SpeedMbit != 2500 || n[1].Link || n[1].SpeedMbit != 0 {
		t.Errorf("net ports %+v", n)
	}
	if got := (Reader{Sys: filepath.Join(root, "none")}).NetPorts(); got == nil || len(got) != 0 {
		t.Error("no ports must be [] not null")
	}
	if got := (Reader{Sys: filepath.Join(root, "none")}).Memory(); got == nil || len(got) != 0 {
		t.Error("no memory must be [] not null")
	}
}

func TestBuildHardware(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	disks := []Disk{
		{Dev: "sdb", Model: "ST8000", SizeBytes: 8e12, Rotary: true, Standby: true},
		{Dev: "sda", Model: "ST8000", SizeBytes: 8e12, Rotary: true, TempC: f(36)},
		{Dev: "nvme1n1", Model: "WD", SizeBytes: 1e12, TempC: f(38)},
		{Dev: "nvme0n1", Model: "Samsung", SizeBytes: 2e12, TempC: f(44)},
		{Dev: "sdc", Model: "USB stick", SizeBytes: 1e10}, // not on a SATA port: no bay
	}
	h := BuildHardware("DXP2800", disks, map[string]int{"sda": 1, "sdb": 2}, 2, []NetPort{{Name: "eno1", Link: true, SpeedMbit: 2500}}, []Dimm{{SizeMB: 32768, Type: "DDR5"}})
	if len(h.Bays) != 2 || !h.Bays[0].Present || h.Bays[0].Device != "sda" || !h.Bays[1].Standby || h.Bays[0].Temp == nil {
		t.Errorf("bays %+v", h.Bays)
	}
	if len(h.NVMe) != 2 || h.NVMe[0].ID != "nvme0n1" || h.NVMe[0].Slot != "m2-1" || h.NVMe[1].Slot != "m2-2" {
		t.Errorf("nvme %+v", h.NVMe)
	}
	if e := BuildHardware("X", nil, nil, 0, nil, nil); len(e.Bays) != 0 || e.NVMe == nil {
		t.Errorf("empty hardware: %+v", e)
	}
	if humanSize(8001563222016) != "7.3T" || humanSize(500107862016) != "465.8G" || sizeBytes("123") != 123 {
		t.Error("sizes")
	}
}

func TestPlatform(t *testing.T) {
	root := t.TempDir()
	r := Reader{Etc: root}
	if r.Platform() != "" {
		t.Errorf("plain Debian: %q", r.Platform())
	}
	os.MkdirAll(filepath.Join(root, "proxmox-backup"), 0o755)
	if r.Platform() != "pbs" {
		t.Errorf("backup server: %q", r.Platform())
	}
	os.MkdirAll(filepath.Join(root, "pve"), 0o755)
	if r.Platform() != "proxmox" {
		t.Errorf("both: %q", r.Platform())
	}
	os.RemoveAll(filepath.Join(root, "proxmox-backup"))
	if r.Platform() != "pve" {
		t.Errorf("virtual environment: %q", r.Platform())
	}
}

func TestNICTempAndCPUInfo(t *testing.T) {
	root := t.TempDir()
	w := func(rel, s string) {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	w("sys/class/net/eno1/device/x", "")
	w("sys/class/net/eno1/carrier", "1\n")
	w("sys/class/net/eno1/speed", "2500\n")
	w("sys/class/net/eno2/device/x", "")
	w("sys/class/hwmon/hwmon3/name", "atlantic\n")
	w("sys/class/hwmon/hwmon3/device/net/eno1/x", "")
	w("sys/class/hwmon/hwmon3/temp1_input", "46500\n")
	w("sys/class/hwmon/hwmon3/temp2_input", "-128000\n") // not wired
	w("sys/class/hwmon/hwmon4/name", "coretemp\n")
	w("sys/class/hwmon/hwmon4/temp1_input", "50000\n") // a CPU is no network card
	w("proc/cpuinfo", "processor\t: 0\nmodel name\t: Intel(R) N100\n\nprocessor\t: 1\nmodel name\t: Intel(R) N100\n")
	r := Reader{Sys: filepath.Join(root, "sys"), Proc: filepath.Join(root, "proc")}
	ports := r.NetPorts()
	if len(ports) != 2 || ports[0].TempC == nil || *ports[0].TempC != 46.5 || ports[1].TempC != nil {
		t.Errorf("only the port whose chip has a sensor shows a temperature: %+v", ports)
	}
	if name, n := r.CPUInfo(); name != "Intel(R) N100" || n != 2 {
		t.Errorf("cpu %q threads %d", name, n)
	}
	if name, n := (Reader{Proc: filepath.Join(root, "none")}).CPUInfo(); name != "" || n != 0 {
		t.Errorf("no cpuinfo, no numbers: %q %d", name, n)
	}
}

func TestBayIsTheAtaPort(t *testing.T) {
	disks := []Disk{{Dev: "sdb", Model: "ST8000"}}
	h := BuildHardware("DXP2800", disks, map[string]int{"sdb": 2}, 2, nil, nil)
	if h.Bays[0].Present || !h.Bays[1].Present || h.Bays[1].Device != "sdb" || h.Bays[1].AtaPort != 2 {
		t.Errorf("a disk alone on ata2 is bay 2: %+v", h.Bays)
	}
	if h := BuildHardware("X", disks, map[string]int{"sdb": 4}, 0, nil, nil); len(h.Bays) != 4 || !h.Bays[3].Present {
		t.Errorf("without a bay count the highest port counts: %+v", h.Bays)
	}
}

func TestSysInfo(t *testing.T) {
	root := t.TempDir()
	w := func(rel, s string) {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	w("etc/os-release", "NAME=\"Debian GNU/Linux\"\nPRETTY_NAME=\"Debian GNU/Linux 13 (trixie)\"\n")
	w("proc/sys/kernel/osrelease", "7.0.14-11-pve\n")
	w("proc/uptime", "3600.55 7000.1\n")
	w("sys/class/dmi/id/bios_version", "EM_DXP2800_V1.0.26\n")
	w("sys/class/dmi/id/bios_date", "01/02/2025\n")
	var asked []string
	r := Reader{Etc: filepath.Join(root, "etc"), Proc: filepath.Join(root, "proc"), Sys: filepath.Join(root, "sys"),
		Run: func(n string, a ...string) ([]byte, error) {
			asked = append(asked, n+" "+strings.Join(a, " "))
			return []byte("4.2.15\n"), nil
		}}
	si := r.SysInfo("pbs")
	if si.OS != "Debian GNU/Linux 13 (trixie)" || si.Kernel != "7.0.14-11-pve" || si.UptimeS != 3600 || si.BIOS != "EM_DXP2800_V1.0.26" || si.BIOSDate != "01/02/2025" || si.ProductVersion != "4.2.15" {
		t.Errorf("%+v", si)
	}
	if len(asked) != 1 || !strings.Contains(asked[0], "proxmox-backup-server") {
		t.Errorf("the PBS version comes from the package proxmox-backup-server: %v", asked)
	}
	if si := r.SysInfo(""); si.ProductVersion != "" || len(asked) != 1 {
		t.Errorf("no product, no question: %+v", si)
	}
}

func TestFillTemps(t *testing.T) {
	root := t.TempDir()
	w := func(rel, s string) {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	w("sys/class/hwmon/hwmon0/name", "coretemp\n")
	w("sys/class/hwmon/hwmon0/temp1_input", "57000\n")
	w("sys/class/hwmon/hwmon1/name", "acpitz\n")
	w("sys/class/hwmon/hwmon1/temp1_input", "29000\n")
	w("sys/class/hwmon/hwmon2/name", "i915\n")
	w("sys/class/hwmon/hwmon2/temp1_input", "51000\n")
	// two SSDs: the hwmon device is the controller (nvme0), the disk is nvme0n1
	for _, n := range []string{"nvme0", "nvme1"} {
		os.MkdirAll(filepath.Join(root, "sys/devices/pci0000:00", n), 0o755)
	}
	for i, n := range []string{"nvme0", "nvme1"} {
		h := filepath.Join(root, "sys/class/hwmon", "hwmon"+string(rune('3'+i)))
		os.MkdirAll(h, 0o755)
		os.WriteFile(filepath.Join(h, "name"), []byte("nvme\n"), 0o644)
		os.Symlink(filepath.Join(root, "sys/devices/pci0000:00", n), filepath.Join(h, "device"))
		os.WriteFile(filepath.Join(h, "temp1_input"), []byte("44000\n"), 0o644)
		os.WriteFile(filepath.Join(h, "temp1_label"), []byte("Composite\n"), 0o644)
	}
	w("sys/class/hwmon/hwmon4/temp2_input", "65000\n")
	w("sys/class/hwmon/hwmon4/temp2_label", "Sensor 1\n")
	h := Hardware{NVMe: []NVMe{{ID: "nvme0n1"}, {ID: "nvme1n1"}}}
	(Reader{Sys: filepath.Join(root, "sys")}).FillTemps(&h)
	if h.CPUChip != "coretemp" || h.BoardC == nil || *h.BoardC != 29 || h.GPUC == nil || *h.GPUC != 51 || h.GPUChip != "i915" {
		t.Errorf("chips and board: %+v", h)
	}
	if len(h.NVMe[0].Readings) != 1 || h.NVMe[0].Readings[0].Label != "Composite" || len(h.NVMe[1].Readings) != 2 || h.NVMe[1].Readings[1].Label != "Sensor 1" || h.NVMe[1].Readings[1].C != 65 {
		t.Errorf("each SSD gets the readings of its own controller: %+v", h.NVMe)
	}
}
