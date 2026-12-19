package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func file(t *testing.T, content string) string {
	p := filepath.Join(t.TempDir(), "gui.js")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBothBlocksAreMarked(t *testing.T) {
	for _, p := range []string{"pbs", "pve"} {
		tg, ok := TargetFor(p)
		if !ok || !strings.Contains(tg.JS, Begin) || !strings.Contains(tg.JS, End) || tg.Script == "" {
			t.Errorf("%s: %+v", p, tg)
		}
	}
	if _, ok := TargetFor("other"); ok {
		t.Error("an unknown product has no web interface")
	}
	if !strings.Contains(PVEJS(), "b.rendered && b.isVisible() && b.getWidth() > 0") || !strings.Contains(PVEJS(), "hb.rendered && hb.isVisible()") {
		t.Error("the VE block must use only buttons that are drawn, and keep a header button only once it is drawn (seen on VE 9.3.1: a button in a part that is not drawn)")
	}
	if i := strings.Index(PVEJS(), "addCornerButton();\n            log("); i < 0 {
		t.Error("the corner button must be added outside the try of the header button, so that a failure there cannot hide it")
	}
	if strings.Contains(PVEJS(), "pbsDashboard") || strings.Contains(PVEJS(), "navigationtree") {
		t.Error("the PVE block must not rely on the Backup Server's components")
	}
}

func TestPVELogoIsInlined(t *testing.T) {
	js := PVEJS()
	if strings.Contains(js, logoMark) || !strings.Contains(js, "data:image/svg+xml;base64,") {
		t.Error("the logo must be part of the VE block as a data URL, VE does not load images from port 8444")
	}
	if strings.Contains(js, "'logo.svg'") || strings.Contains(js, "src() + 'logo.svg'") {
		t.Error("the VE block must not load the logo from the service")
	}
	if tg, _ := TargetFor("pve"); tg.JS != js {
		t.Error("the target carries the same block")
	}
}

func TestApplyRemoveRoundTrip(t *testing.T) {
	orig := "Ext.define('A', {});\nExt.onReady(function(){});\n"
	p := file(t, orig)
	bak := t.TempDir()
	changed, err := Apply(p, JS(), bak)
	if err != nil || !changed {
		t.Fatalf("apply: %v %v", changed, err)
	}
	got, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(got), orig) || !Has(p) {
		t.Error("the original must stay in front of the block")
	}
	if c, _ := Apply(p, JS(), bak); c {
		t.Error("applying twice must not change the file again")
	}
	if c, err := Remove(p); !c || err != nil {
		t.Fatalf("remove: %v %v", c, err)
	}
	got, _ = os.ReadFile(p)
	if strings.TrimSpace(string(got)) != strings.TrimSpace(orig) || Has(p) {
		t.Errorf("remove must give back the original, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(bak, "gui.js.orig")); err != nil {
		t.Error("the original must be backed up on the first apply")
	}
}

func TestReplacesOldBlockAndKeepsMode(t *testing.T) {
	p := file(t, "x\n"+Begin+"\nold\n"+End+"\n")
	os.Chmod(p, 0o640)
	Apply(p, "/* BEGIN ugreen-nas-control-proxmox */\nnew\n/* END ugreen-nas-control-proxmox */\n", "")
	got, _ := os.ReadFile(p)
	if strings.Contains(string(got), "old") || !strings.Contains(string(got), "new") || strings.Count(string(got), Begin) != 1 {
		t.Errorf("old block must be replaced: %q", got)
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", info.Mode())
	}
}

func TestRemoveWithoutBlock(t *testing.T) {
	p := file(t, "plain\n")
	if c, err := Remove(p); c || err != nil {
		t.Errorf("nothing to remove: %v %v", c, err)
	}
	if _, err := Apply(filepath.Join(t.TempDir(), "missing.js"), JS(), ""); err == nil {
		t.Error("a missing file must be an error")
	}
}

func TestBlockHasBothMarkers(t *testing.T) {
	js := JS()
	if !strings.HasPrefix(js, Begin) || !strings.Contains(js, End) || !strings.Contains(js, "navigationtree") || !strings.Contains(js, "container[region=north]") || strings.Contains(js, "fa-microchip") || strings.Count(js, "ugreen-nas-icon") < 3 || !strings.Contains(js, "text: TITLE") || !strings.Contains(js, "first[k]") || !strings.Contains(js, "pbsDashboard") || !strings.Contains(js, "widget.html") || !strings.Contains(js, "fa fa-fw ugreen-nas-icon") || !strings.Contains(js, "ugreen-nas-state") || !strings.Contains(js, "scrolling") || !strings.Contains(js, "columnWidth: 0.49") || strings.Contains(js, "width: 460") {
		t.Error("the embedded block must carry its markers")
	}
}
