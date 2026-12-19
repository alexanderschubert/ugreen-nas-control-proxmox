package main

import (
	"strings"
	"testing"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
)

func TestRenderDiag(t *testing.T) {
	w := sensors.DecodeWatchdog(0x00, 0x80, 0xb4, 0x00)
	out := renderDiag(diagData{
		Version: "1.3.0", Model: "DXP2800", Vendor: "UGREEN", Platform: "pbs",
		Modules: map[string]bool{"it87_wdt": true}, Watchdog: &w,
	})
	for _, want := range []string{"Model: UGREEN DXP2800", "it87_wdt=true", "it87_wdt is loaded", "BIOS watchdog is armed", "0x71=00 0x72=80"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if !strings.Contains(renderDiag(diagData{Modules: map[string]bool{}}), "none found") {
		t.Error("no checks must say so")
	}
}
