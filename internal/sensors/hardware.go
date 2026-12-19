package sensors

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// NetPort is a physical network port: its name, whether it has a link and the negotiated speed.
type NetPort struct {
	Name      string `json:"name"`
	Link      bool   `json:"link"`
	SpeedMbit int    `json:"speed_mbit"`
	// MaxMbit is what the port can do (the case drawing labels the ports by it); 0 where it is not known.
	MaxMbit int `json:"max_mbit,omitempty"`
	// TempC is the highest temperature of the network card's chip, Temps all of them (PHY, MAC); nil where the driver has no sensor.
	TempC *float64      `json:"temp_c,omitempty"`
	Temps []TempReading `json:"temps,omitempty"`
}

// NetPorts lists the physical network ports (virtual interfaces such as bridges and taps have no device link), sorted by name.
func (r Reader) NetPorts() []NetPort {
	out := []NetPort{}
	temps := r.nicReadings()
	ifs, _ := filepath.Glob(filepath.Join(r.Sys, "class/net/*"))
	sort.Strings(ifs)
	for _, i := range ifs {
		if _, err := os.Stat(filepath.Join(i, "device")); err != nil {
			continue
		}
		p := NetPort{Name: filepath.Base(i)}
		if rs, ok := temps[p.Name]; ok {
			p.Temps, p.TempC = rs, maxOf(rs)
		}
		p.Link = read(filepath.Join(i, "carrier")) == "1"
		if v, err := strconv.Atoi(read(filepath.Join(i, "speed"))); err == nil && v > 0 && p.Link {
			p.SpeedMbit = v
		}
		out = append(out, p)
	}
	return out
}

// Dimm is one memory slot as the BIOS describes it (SMBIOS type 17). SizeMB 0 means an empty slot.
type Dimm struct {
	SizeMB       int    `json:"size_mb"`
	Type         string `json:"type"`
	SpeedMT      int    `json:"speed_mt"`
	ConfiguredMT int    `json:"configured_mt"`
	Manufacturer string `json:"manufacturer"`
	PartNumber   string `json:"part_number,omitempty"`
}

var memoryTypes = map[byte]string{0x18: "DDR3", 0x1A: "DDR4", 0x1B: "LPDDR", 0x1C: "LPDDR2", 0x1D: "LPDDR3", 0x1E: "LPDDR4", 0x22: "DDR5", 0x23: "LPDDR5"}

// Memory reads the memory slots from /sys/firmware/dmi/entries/17-*/raw (needs root). A machine without them gives an empty list.
func (r Reader) Memory() []Dimm {
	out := []Dimm{}
	files, _ := filepath.Glob(filepath.Join(r.Sys, "firmware/dmi/entries/17-*/raw"))
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if d, ok := parseDimm(b); ok {
			out = append(out, d)
		}
	}
	return out
}

// parseDimm decodes an SMBIOS type 17 structure with its string set.
func parseDimm(b []byte) (Dimm, bool) {
	if len(b) < 0x17 || b[0] != 17 || int(b[1]) > len(b) || b[1] < 0x17 {
		return Dimm{}, false
	}
	n := int(b[1])
	d := Dimm{}
	size := int(binary.LittleEndian.Uint16(b[12:14]))
	switch {
	case size == 0x7fff && n >= 0x20:
		d.SizeMB = int(binary.LittleEndian.Uint32(b[28:32]) & 0x7fffffff)
	case size == 0xffff:
		d.SizeMB = 0
	case size&0x8000 != 0: // units of KB
		d.SizeMB = (size & 0x7fff) / 1024
	default:
		d.SizeMB = size
	}
	d.Type = memoryTypes[b[18]]
	d.SpeedMT = int(binary.LittleEndian.Uint16(b[21:23]))
	if n >= 0x22 {
		d.ConfiguredMT = int(binary.LittleEndian.Uint16(b[32:34]))
	}
	d.Manufacturer = smbiosString(b, n, int(b[23]))
	if n > 0x1a {
		d.PartNumber = smbiosString(b, n, int(b[0x1a]))
	}
	return d, true
}

func smbiosString(b []byte, formatted, idx int) string {
	if idx <= 0 || formatted >= len(b) {
		return ""
	}
	for i, s := range strings.Split(string(b[formatted:]), "\x00") {
		if i+1 == idx {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// Bay is one drive bay as the case drawing needs it.
type Bay struct {
	Bay       int      `json:"bay"`
	Present   bool     `json:"present"`
	Device    string   `json:"device,omitempty"`
	Model     string   `json:"model,omitempty"`
	Serial    string   `json:"serial,omitempty"`
	SizeBytes int64    `json:"size_bytes,omitempty"`
	HDD       bool     `json:"hdd"`
	Role      string   `json:"role,omitempty"`
	ID        string   `json:"id,omitempty"`
	Temp      *float64 `json:"temp"`
	Standby   bool     `json:"standby"`
	// AtaPort is the number N of the ATA port ataN the disk sits on, which is the bay.
	AtaPort int `json:"ata_port,omitempty"`
}

// NVMe is an SSD in an M.2 slot. Slots are assigned in the order of the device names (m2-1, m2-2): an assumption until
// a device test confirms the slot of each drive.
type NVMe struct {
	ID        string   `json:"id"`
	Model     string   `json:"model"`
	Slot      string   `json:"slot"`
	SizeBytes int64    `json:"size_bytes"`
	Temp      *float64 `json:"temp"`
	Boot      bool     `json:"boot"`
	Role      string   `json:"role,omitempty"`
	// PCI is the PCIe address, which orders the SSDs of a box that has no fixed slots; empty where it is not known.
	PCI string `json:"pci,omitempty"`
	// Readings are the temperatures of the SSD's sensor chip (Composite, Sensor 1, ...).
	Readings []TempReading `json:"readings,omitempty"`
}

// Hardware is what the case drawings of the page show: bays with their drives, network ports, SSDs and memory.
type Hardware struct {
	CPU     string    `json:"cpu,omitempty"`
	Threads int       `json:"threads,omitempty"`
	Model   string    `json:"model"`
	Bays    []Bay     `json:"bays"`
	Net     []NetPort `json:"net"`
	NVMe    []NVMe    `json:"nvme"`
	Memory  []Dimm    `json:"memory"`
	// Board, graphics and CPU chip, for the Sensors page.
	CPUChip string   `json:"cpu_chip,omitempty"`
	BoardC  *float64 `json:"board_c,omitempty"`
	GPUC    *float64 `json:"gpu_c,omitempty"`
	GPUChip string   `json:"gpu_chip,omitempty"`
	// CoreC is the hottest single core, where the CPU chip labels its cores (coretemp).
	CoreC *float64 `json:"core_c,omitempty"`
}

// BuildHardware puts the pieces together. order maps SATA disks to bay numbers, the ATA port numbers (ATABays); bays is the number of
// bays of the model (0: the highest port number there is).
func BuildHardware(model string, disks []Disk, order map[string]int, bays int, net []NetPort, mem []Dimm) Hardware {
	if bays == 0 {
		for _, n := range order {
			bays = max(bays, n)
		}
	}
	h := Hardware{Model: model, Bays: make([]Bay, bays), Net: net, NVMe: []NVMe{}, Memory: mem}
	for i := range h.Bays {
		h.Bays[i] = Bay{Bay: i + 1}
	}
	var nvmes []Disk
	for _, d := range disks {
		if strings.HasPrefix(d.Dev, "nvme") {
			nvmes = append(nvmes, d)
			continue
		}
		if n := order[d.Dev]; n >= 1 && n <= bays {
			h.Bays[n-1] = Bay{Bay: n, AtaPort: n, Present: true, Device: d.Dev, Model: d.Model, Serial: d.Serial, SizeBytes: d.SizeBytes, HDD: d.Rotary, ID: d.Dev, Temp: d.TempC, Standby: d.Standby}
		}
	}
	sort.Slice(nvmes, func(i, j int) bool { return nvmes[i].Dev < nvmes[j].Dev })
	for i, d := range nvmes {
		slot := "m2"
		if i < 2 {
			slot = "m2-" + strconv.Itoa(i+1)
		}
		h.NVMe = append(h.NVMe, NVMe{ID: d.Dev, Model: d.Model, Slot: slot, SizeBytes: d.SizeBytes, Temp: d.TempC})
	}
	return h
}

// Platform says which Proxmox product runs on this machine: "pbs" (Backup Server), "pve" (Virtual Environment), "proxmox" (both) or ""
// (neither, for example plain Debian). It follows the configuration directories the products create.
func (r Reader) Platform() string {
	has := func(dir string) bool { i, err := os.Stat(filepath.Join(r.Etc, dir)); return err == nil && i.IsDir() }
	switch pbs, pve := has("proxmox-backup"), has("pve"); {
	case pbs && pve:
		return "proxmox"
	case pbs:
		return "pbs"
	case pve:
		return "pve"
	}
	return ""
}

// FillTemps adds the sensor temperatures for the Sensors page: the chips of the CPU, board and graphics, and the readings of the SSDs.
func (r Reader) FillTemps(h *Hardware) {
	h.CPUChip, h.BoardC, h.GPUC, h.GPUChip = r.boardTemps()
	h.CoreC = r.coreMax()
	nv := r.nvmeReadings()
	for i := range h.NVMe {
		ctrl := h.NVMe[i].ID
		if k := strings.LastIndex(ctrl, "n"); k > 4 { // nvme0n1 -> nvme0
			ctrl = ctrl[:k]
		}
		h.NVMe[i].Readings = nv[ctrl]
	}
}
