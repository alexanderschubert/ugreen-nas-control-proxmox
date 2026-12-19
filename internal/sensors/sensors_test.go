package sensors

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReader(t *testing.T) {
	root := t.TempDir()
	write(t, root, "sys/class/dmi/id/product_name", "DXP4800 GT\n")
	write(t, root, "sys/class/hwmon/hwmon0/name", "coretemp\n")
	write(t, root, "sys/class/hwmon/hwmon0/temp1_input", "48000\n")
	write(t, root, "sys/class/hwmon/hwmon0/temp2_input", "52000\n")
	write(t, root, "sys/class/hwmon/hwmon1/name", "it8613\n")
	write(t, root, "sys/class/hwmon/hwmon1/fan1_input", "1180\n")
	write(t, root, "sys/class/hwmon/hwmon1/pwm1", "96\n")
	write(t, root, "proc/modules", "i2c_dev 24576 0 - Live 0x0\n")
	write(t, root, "dev/i2c-0", "")
	r := Reader{Sys: filepath.Join(root, "sys"), Dev: filepath.Join(root, "dev"), Proc: filepath.Join(root, "proc"),
		Run: func(n string, a ...string) ([]byte, error) {
			if n == "lsblk" {
				return []byte(`{"blockdevices":[{"name":"sda","model":"ST8000VN004","size":"7.3T","rota":true,"type":"disk"},{"name":"loop0","model":null,"size":"1G","rota":false,"type":"loop"}]}`), nil
			}
			return []byte(`{"temperature":{"current":36}}`), nil
		}}
	if r.Model() != "DXP4800 GT" {
		t.Errorf("model %q", r.Model())
	}
	if c := r.CPUTemp(); c == nil || *c != 52 {
		t.Errorf("cpu %v", c)
	}
	if f := r.Fans(); len(f) != 1 || f[0].RPM != 1180 || f[0].PWM == nil || *f[0].PWM != 96 {
		t.Errorf("fans %+v", f)
	}
	if d := r.Disks(); len(d) != 1 || d[0].TempC == nil || *d[0].TempC != 36 || !d[0].Rotary {
		t.Errorf("disks %+v", d)
	}
	if l := r.LEDs(); !l.I2CDevModule || len(l.Buses) != 1 {
		t.Errorf("leds %+v", l)
	}
}

func TestMissingTree(t *testing.T) {
	r := Reader{Sys: "/nonexistent", Dev: "/nonexistent", Proc: "/nonexistent", Run: func(string, ...string) ([]byte, error) { return nil, os.ErrNotExist }}
	if r.Model() != "" || r.CPUTemp() != nil || len(r.Fans()) != 0 || len(r.Disks()) != 0 || r.LEDs().I2CDevModule {
		t.Error("a missing tree must give empty values")
	}
	// The page reads .length: empty lists must be [] in JSON, never null.
	for name, v := range map[string]any{"fans": r.Fans(), "disks": r.Disks(), "buses": r.LEDs().Buses} {
		if b, _ := json.Marshal(v); string(b) != "[]" {
			t.Errorf("%s encodes as %s, want []", name, b)
		}
	}
}

func TestI2CBuiltIn(t *testing.T) {
	root := t.TempDir()
	write(t, root, "sys/class/i2c-dev/i2c-0/name", "x")
	r := Reader{Sys: filepath.Join(root, "sys"), Dev: filepath.Join(root, "dev"), Proc: filepath.Join(root, "proc")}
	if !r.LEDs().I2CDevModule {
		t.Error("i2c-dev built into the kernel must count as available")
	}
}

func TestHottestDiskSkipsExcluded(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	disks := []Disk{{Dev: "sda", Serial: "A1", TempC: f(40)}, {Dev: "sdb", Serial: "B2", TempC: f(61)}, {Dev: "sdc", TempC: f(50)}, {Dev: "sdd"}}
	if h := HottestDisk(disks, nil, 0); h == nil || *h != 61 {
		t.Fatalf("all drives count: %v", h)
	}
	if h := HottestDisk(disks, []string{"B2"}, 0); h == nil || *h != 50 {
		t.Fatalf("a serial leaves the drive out: %v", h)
	}
	if h := HottestDisk(disks, []string{"sdc"}, 0); h == nil || *h != 61 {
		t.Fatalf("the device name is the key of a drive without serial: %v", h)
	}
	if h := HottestDisk(disks, []string{"A1", "B2", "sdc"}, 0); h != nil {
		t.Fatalf("nothing left counts: %v", h)
	}
}

func TestHottestDiskNVMeOffset(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	disks := []Disk{{Dev: "sda", TempC: f(40)}, {Dev: "nvme0n1", TempC: f(55)}}
	if h := HottestDisk(disks, nil, 0); *h != 55 {
		t.Fatalf("no offset: %v", *h)
	}
	if h := HottestDisk(disks, nil, 15); *h != 40 {
		t.Fatalf("the NVMe counts 15 cooler, the hard disk wins: %v", *h)
	}
	if h := HottestDisk(disks[1:], nil, 15); *h != 40 {
		t.Fatalf("the NVMe alone is 55-15: %v", *h)
	}
	if h := HottestDisk(disks[:1], nil, 15); *h != 40 {
		t.Fatalf("a hard disk is never reduced: %v", *h)
	}
}
