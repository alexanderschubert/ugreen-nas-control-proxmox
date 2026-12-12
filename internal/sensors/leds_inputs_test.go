package sensors

import (
	"os"
	"path/filepath"
	"testing"
)

// A bay without a disk does not move the others up: the disk on ata2 is bay 2, whatever sits in bay 1.
func TestATABays(t *testing.T) {
	root := t.TempDir()
	sys := filepath.Join(root, "sys")
	for dev, ata := range map[string]string{"sdb": "ata4", "sda": "ata2"} {
		real := filepath.Join(sys, "devices/pci0000:00/0000:00:17.0", ata, "host0/target0:0:0/0:0:0:0/block", dev)
		os.MkdirAll(real, 0o755)
		os.MkdirAll(filepath.Join(sys, "block"), 0o755)
		os.Symlink(real, filepath.Join(sys, "block", dev))
	}
	nv := filepath.Join(sys, "devices/pci0000:00/0000:00:1d.0/0000:3a:00.0/nvme/nvme0/nvme0n1")
	os.MkdirAll(nv, 0o755)
	os.Symlink(nv, filepath.Join(sys, "block/nvme0n1"))
	got := Reader{Sys: sys}.ATABays()
	if got["sda"] != 2 || got["sdb"] != 4 || got["nvme0n1"] != 0 || len(got) != 2 {
		t.Errorf("bays %v", got)
	}
}

func TestNetLink(t *testing.T) {
	sys := filepath.Join(t.TempDir(), "sys")
	mk := func(name string, phys bool, carrier string) {
		d := filepath.Join(sys, "class/net", name)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "carrier"), []byte(carrier), 0o644)
		if phys {
			os.MkdirAll(filepath.Join(d, "device"), 0o755)
		}
	}
	mk("vmbr0", false, "1\n")
	mk("eno1", true, "0\n")
	if l := (Reader{Sys: sys}).NetLink(); l == nil || *l {
		t.Errorf("a bridge with carrier must not count: %v", l)
	}
	mk("eno2", true, "1\n")
	if l := (Reader{Sys: sys}).NetLink(); l == nil || !*l {
		t.Errorf("link up: %v", l)
	}
	if l := (Reader{Sys: filepath.Join(t.TempDir(), "none")}).NetLink(); l != nil {
		t.Error("no ports: nil")
	}
}

func TestI801Bus(t *testing.T) {
	root := t.TempDir()
	write(t, root, "sys/class/i2c-dev/i2c-3/name", "Synopsys DesignWare I2C adapter\n")
	write(t, root, "sys/class/i2c-dev/i2c-0/name", "SMBus I801 adapter at 0000:00:1f.4\n")
	r := Reader{Sys: filepath.Join(root, "sys"), Dev: "/dev"}
	if r.I801Bus() != "/dev/i2c-0" {
		t.Errorf("bus %q", r.I801Bus())
	}
}
