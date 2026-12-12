// Package gui puts the UGREEN NAS Control page into the Proxmox Backup Server web interface: a block of JavaScript is
// appended to the interface's script, between markers, and put back after every package update by an apt hook.
// The interface has no plug-in mechanism, so this is a patch; it is removed with Remove and never touches anything else.
package gui

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Markers around the block that is added.
const (
	Begin = "/* BEGIN ugreen-nas-control-proxmox */"
	End   = "/* END ugreen-nas-control-proxmox */"
)

//go:embed pbs.js
var pbsJS string

// PBS is the script of the Proxmox Backup Server web interface.
const PBS = "/usr/share/javascript/proxmox-backup/js/proxmox-backup-gui.js"

// JS is the block for the Backup Server interface.
func JS() string { return pbsJS }

// Strip removes the block, if there is one.
func Strip(src string) string {
	i := strings.Index(src, Begin)
	if i < 0 {
		return src
	}
	j := strings.Index(src[i:], End)
	if j < 0 {
		return src[:i]
	}
	rest := src[i+j+len(End):]
	return strings.TrimRight(src[:i], "\n") + "\n" + strings.TrimLeft(rest, "\n")
}

// Apply appends js to the script at path, replacing an older block. The first time the original is kept in backupDir.
// It reports whether the file changed.
func Apply(path, js, backupDir string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	cur := string(b)
	if backupDir != "" {
		bak := filepath.Join(backupDir, filepath.Base(path)+".orig")
		if _, err := os.Stat(bak); errors.Is(err, os.ErrNotExist) && !strings.Contains(cur, Begin) {
			if err := os.MkdirAll(backupDir, 0o755); err != nil {
				return false, err
			}
			if err := os.WriteFile(bak, b, 0o644); err != nil {
				return false, fmt.Errorf("cannot keep a backup of %s: %w", path, err)
			}
		}
	}
	next := strings.TrimRight(Strip(cur), "\n") + "\n" + js
	if !strings.HasSuffix(next, "\n") {
		next += "\n"
	}
	if next == cur {
		return false, nil
	}
	return true, write(path, next)
}

// Remove takes the block out again. It reports whether the file changed.
func Remove(path string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	if !strings.Contains(string(b), Begin) {
		return false, nil
	}
	return true, write(path, Strip(string(b)))
}

// Has reports whether the script carries the block.
func Has(path string) bool {
	b, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(b), Begin)
}

func write(path, content string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp := path + ".ugreen-tmp"
	if err := os.WriteFile(tmp, []byte(content), info.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
