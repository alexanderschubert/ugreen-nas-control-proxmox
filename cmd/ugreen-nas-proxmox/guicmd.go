package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/gui"
)

const (
	aptHookPath = "/etc/apt/apt.conf.d/99ugreen-nas-control-proxmox"
	guiState    = "/var/lib/ugreen-nas-control-proxmox/gui"
	guiBackup   = "/var/lib/ugreen-nas-control-proxmox/gui-backup"
	argsFile    = "/etc/default/ugreen-nas-control-proxmox"

	pbsCert = "/etc/proxmox-backup/proxy.pem"
	pbsKey  = "/etc/proxmox-backup/proxy.key"

	localArgs = "-listen 127.0.0.1:8444 -config /etc/ugreen-nas-control/config.json -monitor"
	pbsArgs   = "-listen 0.0.0.0:8444 -config /etc/ugreen-nas-control/config.json -monitor -tls-cert " + pbsCert + " -tls-key " + pbsKey + " -auth pbs"
)

func writeArgs(args string) error {
	return os.WriteFile(argsFile, []byte("# Arguments of the service; written by ugreen-nas-proxmox -gui-install and -gui-remove.\nUGREEN_ARGS=\""+args+"\"\n"), 0o644)
}

// guiInstall adds the page to the Backup Server web interface and switches the service to HTTPS with the Proxmox login.
func guiInstall() int {
	for _, f := range []string{pbsCert, pbsKey} {
		if _, err := os.Stat(f); err != nil {
			fmt.Fprintf(os.Stderr, "%s not found: is this a Proxmox Backup Server? (the page needs the server's certificate)\n", f)
			return 1
		}
	}
	changed, err := gui.Apply(gui.PBS, gui.JS(), guiBackup)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot patch %s: %v\n", gui.PBS, err)
		return 1
	}
	if err := os.MkdirAll("/var/lib/ugreen-nas-control-proxmox", 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := os.WriteFile(guiState, []byte("pbs\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	hook := "// Put the UGREEN NAS Control entry back after a package update replaced the web interface script.\n" +
		"DPkg::Post-Invoke { \"if [ -x /usr/bin/ugreen-nas-proxmox ]; then /usr/bin/ugreen-nas-proxmox -gui-refresh || true; fi\"; };\n"
	if err := os.WriteFile(aptHookPath, []byte(hook), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := writeArgs(pbsArgs); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("web interface script %s: %s\n", gui.PBS, map[bool]string{true: "patched", false: "already patched"}[changed])
	fmt.Println("service arguments written to", argsFile, "(HTTPS on port 8444 with the server certificate, login through Proxmox, only root@pam may change settings)")
	fmt.Println("next: systemctl restart ugreen-nas-control-proxmox, then reload the web interface (Ctrl+F5)")
	fmt.Println("port 8444 must be reachable from the browser; the page is only shown to logged-in users")
	return 0
}

// guiRemove takes the page out of the web interface and puts the service back on localhost.
func guiRemove() int {
	rc := 0
	if changed, err := gui.Remove(gui.PBS); err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, "cannot restore the web interface script:", err)
		rc = 1
	} else if changed {
		fmt.Println("web interface script restored")
	}
	for _, f := range []string{aptHookPath, guiState} {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, err)
			rc = 1
		}
	}
	if _, err := os.Stat(argsFile); err == nil {
		if err := writeArgs(localArgs); err != nil {
			fmt.Fprintln(os.Stderr, err)
			rc = 1
		} else {
			fmt.Println("service arguments are back to localhost; restart the service")
		}
	}
	return rc
}

// guiRefresh runs from the apt hook: if the page was installed and an update removed the patch, put it back.
func guiRefresh() int {
	b, err := os.ReadFile(guiState)
	if err != nil || strings.TrimSpace(string(b)) != "pbs" {
		return 0
	}
	if gui.Has(gui.PBS) {
		return 0
	}
	if _, err := gui.Apply(gui.PBS, gui.JS(), guiBackup); err != nil {
		fmt.Fprintln(os.Stderr, "ugreen-nas-control-proxmox: cannot restore the web interface entry:", err)
		return 1
	}
	fmt.Println("ugreen-nas-control-proxmox: web interface entry restored")
	return 0
}
