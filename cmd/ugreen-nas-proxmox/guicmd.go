package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/gui"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
)

const (
	aptHookPath = "/etc/apt/apt.conf.d/99ugreen-nas-control-proxmox"
	guiState    = "/var/lib/ugreen-nas-control-proxmox/gui"
	guiBackup   = "/var/lib/ugreen-nas-control-proxmox/gui-backup"
	argsFile    = "/etc/default/ugreen-nas-control-proxmox"

	pbsCert = "/etc/proxmox-backup/proxy.pem"
	pbsKey  = "/etc/proxmox-backup/proxy.key"
	pveCert = "/etc/pve/local/pve-ssl.pem"
	pveKey  = "/etc/pve/local/pve-ssl.key"

	localArgs = "-listen 127.0.0.1:8444 -config /etc/ugreen-nas-control/config.json -monitor"
	pbsArgs   = "-listen 0.0.0.0:8444 -config /etc/ugreen-nas-control/config.json -monitor -tls-cert " + pbsCert + " -tls-key " + pbsKey + " -auth pbs"
	pveArgs   = "-listen 0.0.0.0:8444 -config /etc/ugreen-nas-control/config.json -monitor -tls-cert " + pveCert + " -tls-key " + pveKey + " -auth pve"
)

// guiProduct is the Proxmox product of this machine: the one the installed packages say, else the one whose web interface script exists.
func guiProduct() string {
	if p := sensors.System().Platform(); p == "pbs" || p == "pve" {
		return p
	}
	for _, p := range []string{"pbs", "pve"} {
		if t, _ := gui.TargetFor(p); fileExists(t.Script) {
			return p
		}
	}
	return ""
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func writeArgs(args string) error {
	return os.WriteFile(argsFile, []byte("# Arguments of the service; written by ugreen-nas-proxmox -gui-install and -gui-remove.\nUGREEN_ARGS=\""+args+"\"\n"), 0o644)
}

// guiInstall adds the page to the web interface of this machine (Backup Server or VE) and switches the service to HTTPS with the Proxmox login.
func guiInstall() int {
	product := guiProduct()
	tg, ok := gui.TargetFor(product)
	if !ok {
		fmt.Fprintln(os.Stderr, "no Proxmox web interface found: is this a Proxmox Backup Server or Proxmox VE?")
		return 1
	}
	cert, key, args := pbsCert, pbsKey, pbsArgs
	if product == "pve" {
		cert, key, args = pveCert, pveKey, pveArgs
	}
	for _, f := range []string{cert, key} {
		if _, err := os.Stat(f); err != nil {
			fmt.Fprintf(os.Stderr, "%s not found: the page needs the server's certificate\n", f)
			return 1
		}
	}
	changed, err := gui.Apply(tg.Script, tg.JS, guiBackup)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot patch %s: %v\n", tg.Script, err)
		return 1
	}
	if err := os.MkdirAll("/var/lib/ugreen-nas-control-proxmox", 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := os.WriteFile(guiState, []byte(product+"\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	hook := "// Put the UGREEN NAS Control entry back after a package update replaced the web interface script.\n" +
		"DPkg::Post-Invoke { \"if [ -x /usr/bin/ugreen-nas-proxmox ]; then /usr/bin/ugreen-nas-proxmox -gui-refresh || true; fi\"; };\n"
	if err := os.WriteFile(aptHookPath, []byte(hook), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := writeArgs(args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("web interface script %s: %s\n", tg.Script, map[bool]string{true: "patched", false: "already patched"}[changed])
	fmt.Println("service arguments written to", argsFile, "(HTTPS on port 8444 with the server certificate, login through Proxmox, only root@pam may change settings)")
	fmt.Println("next: systemctl restart ugreen-nas-control-proxmox, then reload the web interface (Ctrl+F5)")
	fmt.Println("port 8444 must be reachable from the browser; the page is only shown to logged-in users")
	return 0
}

// guiRemove takes the page out of the web interface and puts the service back on localhost.
func guiRemove() int {
	rc := 0
	for _, p := range []string{"pbs", "pve"} {
		tg, _ := gui.TargetFor(p)
		if changed, err := gui.Remove(tg.Script); err != nil && !os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, "cannot restore the web interface script:", err)
			rc = 1
		} else if changed {
			fmt.Println("web interface script restored:", tg.Script)
		}
	}
	for _, f := range []string{aptHookPath, guiState} {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, err)
			rc = 1
		}
	}
	if _, err := os.Stat(argsFile); err == nil {
		// The Proxmox VE package starts with HTTPS and the Proxmox login from the beginning; only the Backup Server goes back to localhost.
		args, where := localArgs, "localhost"
		if guiProduct() == "pve" {
			args, where = pveArgs, "the package default (HTTPS with the Proxmox login)"
		}
		if err := writeArgs(args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			rc = 1
		} else {
			fmt.Println("service arguments are back to " + where + "; restart the service")
		}
	}
	return rc
}

// guiRefresh runs from the apt hook: if the page was installed and an update removed the patch, put it back.
func guiRefresh() int {
	b, err := os.ReadFile(guiState)
	if err != nil {
		return 0
	}
	tg, ok := gui.TargetFor(strings.TrimSpace(string(b)))
	if !ok || gui.Has(tg.Script) {
		return 0
	}
	if _, err := gui.Apply(tg.Script, tg.JS, guiBackup); err != nil {
		fmt.Fprintln(os.Stderr, "ugreen-nas-control-proxmox: cannot restore the web interface entry:", err)
		return 1
	}
	fmt.Println("ugreen-nas-control-proxmox: web interface entry restored")
	return 0
}
