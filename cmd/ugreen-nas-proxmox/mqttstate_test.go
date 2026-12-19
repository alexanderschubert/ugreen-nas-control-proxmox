package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/config"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/server"
)

func TestMQTTStateOfTheDemo(t *testing.T) {
	state, _ := server.NewDemoState("dxp4800-gt", "pve")
	src := server.Demo{Start: time.Now(), State: state}
	st := buildMQTTState(src, config.Default(), "1.3.0", nil, time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC))
	if st.Model != "DXP4800 GT" || st.Platform != "pve" || st.Version != "1.3.0" || len(st.Bays) != 4 || len(st.NVMe) != 2 || len(st.Net) == 0 {
		t.Errorf("%+v", st)
	}
	if st.Time != "2026-12-19T12:00:00Z" || st.CPUC == nil || len(st.Fans) != 1 {
		t.Errorf("%+v", st)
	}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"model":"DXP4800 GT"`, `"cpu_c":`, `"bays":[`, `"alarms":[]`, `"jobs":{"running":false,"failed":false}`} {
		if !strings.Contains(string(b), k) {
			t.Errorf("%s is missing in %s", k, b)
		}
	}
}

func TestMQTTAlarms(t *testing.T) {
	state, _ := server.NewDemoState("dxp4800-gt", "pbs") // its hottest drive is at 47 °C, the CPU between 44 and 60
	src := server.Demo{Start: time.Now(), State: state}
	cfg := config.Default()
	cfg.Limits.CPU, cfg.Limits.Disk = 70, 40
	st := buildMQTTState(src, cfg, "x", nil, time.Now())
	codes := map[string]bool{}
	for _, a := range st.Alarms {
		codes[a.Code] = true
	}
	if !codes["disk_hot"] || codes["cpu_hot"] {
		t.Errorf("limits cpu 70 disk 40 against the demo values: %+v", st.Alarms)
	}
	cfg.Limits.CPU = 70
	cfg.Limits.Disk = 65
	if st := buildMQTTState(src, cfg, "x", nil, time.Now()); len(st.Alarms) != 0 {
		t.Errorf("nothing is hot: %+v", st.Alarms)
	}
}

func TestPoolJobCacheNilIsEmpty(t *testing.T) {
	var c *poolJobCache
	if c.Pool("sda") != "" || c.Jobs().Failed || c.Jobs().Running {
		t.Error("a missing cache says nothing")
	}
}
