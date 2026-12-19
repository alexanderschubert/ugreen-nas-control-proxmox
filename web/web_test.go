package web

import "testing"

func TestEmbeddedFiles(t *testing.T) {
	for _, f := range []string{"index.html", "app.js", "case-extra.js", "style.css", "logo.svg", "widget.html", "widget.js", "vendor/plugin.css", "vendor/plugin-ui.js"} {
		if b, err := Files.ReadFile(f); err != nil || len(b) < 100 {
			t.Errorf("%s must be embedded: %v", f, err)
		}
	}
}

func TestVendoredFilesNameTheirOrigin(t *testing.T) {
	for _, f := range []string{"vendor/plugin.css", "vendor/plugin-ui.js"} {
		b, _ := Files.ReadFile(f)
		if head := string(b[:120]); !contains(head, "Vendored from https://github.com/ugreen-nas-control/ugreen-nas-control at ") {
			t.Errorf("%s must start with its origin and commit: %q", f, head)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
