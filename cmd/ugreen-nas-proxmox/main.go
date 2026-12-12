// Command ugreen-nas-proxmox is the prototype: a read-only status page for UGREEN NAS under Proxmox VE.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/config"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/sensors"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/server"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/web"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8444", "address to listen on; the page has no login, keep it on localhost or behind a proxy")
	cfgPath := flag.String("config", "/etc/ugreen-nas-control/config.json", "settings file")
	demo := flag.Bool("demo", false, "serve made-up numbers instead of reading the machine")
	flag.Parse()

	store, err := config.Open(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	var src server.Source = sensors.System()
	if *demo {
		src = server.Demo{Start: time.Now()}
	}
	log.Printf("listening on http://%s (demo=%v, read only: no fan or LED writes)", *listen, *demo)
	log.Fatal(http.ListenAndServe(*listen, server.Handler(src, store, *demo, web.Files)))
}
