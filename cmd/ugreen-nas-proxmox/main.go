// Command ugreen-nas-proxmox: a status page for UGREEN NAS under Proxmox VE and Backup Server, plus a one-shot fan test.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/config"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/fantest"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/hw"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/sensors"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/internal/server"
	"github.com/alexanderschubert/ugreen-nas-control-proxmox/web"
)

const (
	lockPath    = "/run/ugreen-nas-control-proxmox.lock"
	restorePath = "/run/ugreen-nas-control-proxmox.fantest.json"
)

// real is the machine: the reader, the probe made once at start and, with -monitor, the open chip.
type real struct {
	sensors.Reader
	probe sensors.Probe
	chip  *sensors.Chip
}

func (r real) Probe() sensors.Probe { return r.probe }

func (r real) Monitor() *sensors.Monitor {
	if r.chip == nil {
		return nil
	}
	m := r.chip.Snapshot()
	return &m
}

func fileLock() (func(), error) { return hw.Lock(lockPath) }

func probe(r sensors.Reader, superio bool) sensors.Probe {
	p := sensors.Probe{LED: r.ProbeLED()}
	if !superio {
		return p
	}
	unlock, err := hw.Lock(lockPath)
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

func openChip() (*sensors.Chip, func(), error) {
	ports, err := hw.OpenPorts("/dev/port")
	if err != nil {
		return nil, nil, err
	}
	chip, err := sensors.OpenChip(ports, fileLock)
	if err != nil {
		ports.Close()
		return nil, nil, err
	}
	return chip, func() { ports.Close() }, nil
}

func main() {
	listen := flag.String("listen", "127.0.0.1:8444", "address to listen on; the page has no login, keep it on localhost or behind a proxy")
	cfgPath := flag.String("config", "/etc/ugreen-nas-control/config.json", "settings file")
	demo := flag.Bool("demo", false, "serve made-up numbers instead of reading the machine")
	superio := flag.Bool("probe-superio", false, "also read the Super-I/O chip ID and the fan monitor once through /dev/port")
	once := flag.Bool("probe-once", false, "print the hardware probe as JSON and exit")
	monitor := flag.Bool("monitor", false, "read the IT8613E fan monitor live (read only) and show it on the page")
	allow := flag.String("allow-host", "", "comma separated extra Host names the page may be reached by")
	test := flag.Bool("fan-test", false, "one-shot fan test: set one header to a speed for a few seconds, then put the registers back")
	restoreOnly := flag.Bool("fan-restore", false, "put back what an interrupted fan test left behind")
	yes := flag.Bool("yes-write", false, "confirms that -fan-test writes to the fan chip")
	header := flag.Int("header", 3, "fan header for -fan-test (2, 3 or 4)")
	pct := flag.Int("pct", 40, "speed in percent for -fan-test (not below 25)")
	secs := flag.Int("seconds", 20, "duration of -fan-test (5..120)")
	cpuLimit := flag.Float64("cpu-limit", 75, "-fan-test aborts at this CPU temperature")
	flag.Parse()

	if *test || *restoreOnly {
		os.Exit(runFanTool(*test, *yes, *header, *pct, *secs, *cpuLimit))
	}

	store, err := config.Open(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	var src server.Source
	if *demo {
		src = server.Demo{Start: time.Now()}
	} else {
		r := sensors.System()
		real := real{Reader: r, probe: probe(r, *superio)}
		if *monitor {
			chip, _, err := openChip()
			if err != nil {
				log.Printf("fan monitor not available: %v", err)
			} else {
				real.chip = chip
			}
		}
		src = real
	}
	if *once {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(src.Probe())
		return
	}
	var hosts []string
	if *allow != "" {
		hosts = strings.Split(*allow, ",")
	}
	log.Printf("listening on http://%s (demo=%v, monitor=%v; the service only reads)", *listen, *demo, *monitor)
	log.Fatal(http.ListenAndServe(*listen, server.Handler(src, store, *demo, web.Files, hosts...)))
}

func runFanTool(test, yes bool, header, pct, secs int, cpuLimit float64) int {
	chip, closeFn, err := openChip()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot open the fan chip:", err)
		return 1
	}
	defer closeFn()
	if !test {
		if err := fantest.Restore(chip, restorePath); err != nil {
			fmt.Fprintln(os.Stderr, "restore:", err)
			return 1
		}
		fmt.Println("restored")
		return 0
	}
	if !yes {
		fmt.Fprintln(os.Stderr, "-fan-test writes to the fan chip: add -yes-write to confirm")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	cpu := sensors.System()
	err = fantest.Run(ctx, chip, fantest.Options{Header: header, Pct: pct, Seconds: secs, FloorPct: 25, CPULimit: cpuLimit,
		CPUTemp: cpu.CPUTemp, RestoreTo: restorePath, Log: func(s string) { fmt.Println(s) }})
	if err != nil {
		fmt.Fprintln(os.Stderr, "fan test:", err)
		return 1
	}
	fmt.Println("done")
	return 0
}
