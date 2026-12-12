// Command ugreen-nas-proxmox is the prototype: a read-only status page for UGREEN NAS under Proxmox VE and Backup Server.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/config"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/hw"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/sensors"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/server"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/web"
)

// real is the machine: the reader plus the probe made once at start.
type real struct {
	sensors.Reader
	probe sensors.Probe
}

func (r real) Probe() sensors.Probe { return r.probe }

func probe(r sensors.Reader, superio bool) sensors.Probe {
	p := sensors.Probe{LED: r.ProbeLED()}
	if !superio {
		return p
	}
	unlock, err := hw.Lock("/run/ugreen-nas-control-proxmox.lock")
	if err != nil {
		p.SuperIO = sensors.SuperIOProbe{Checked: true, Error: err.Error()}
		return p
	}
	defer unlock()
	ports, err := hw.OpenPorts("/dev/port")
	if err != nil {
		p.SuperIO = sensors.SuperIOProbe{Checked: true, Error: err.Error()}
		return p
	}
	defer ports.Close()
	p.SuperIO = r.ProbeSuperIO(ports)
	return p
}

func main() {
	listen := flag.String("listen", "127.0.0.1:8444", "address to listen on; the page has no login, keep it on localhost or behind a proxy")
	cfgPath := flag.String("config", "/etc/ugreen-nas-control/config.json", "settings file")
	demo := flag.Bool("demo", false, "serve made-up numbers instead of reading the machine")
	superio := flag.Bool("probe-superio", false, "also read the Super-I/O chip ID through /dev/port (index/data port access, no setting is changed)")
	once := flag.Bool("probe-once", false, "print the hardware probe as JSON and exit")
	flag.Parse()

	store, err := config.Open(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	var src server.Source
	if *demo {
		src = server.Demo{Start: time.Now()}
	} else {
		r := sensors.System()
		src = real{Reader: r, probe: probe(r, *superio)}
	}
	if *once {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(src.Probe())
		return
	}
	log.Printf("listening on http://%s (demo=%v, read only: no fan or LED writes)", *listen, *demo)
	log.Fatal(http.ListenAndServe(*listen, server.Handler(src, store, *demo, web.Files)))
}
