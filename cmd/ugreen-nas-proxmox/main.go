// Command ugreen-nas-proxmox: a status page for UGREEN NAS under Proxmox VE and Backup Server, plus a one-shot fan test.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/config"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/control"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/fantest"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/history"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/hw"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/led"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/mqtt"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/notify"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/panel"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/regstate"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/server"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/update"
	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/web"
)

const (
	lockPath    = "/run/ugreen-nas-control-proxmox.lock"
	ledLockPath = "/run/ugreen-nas-control-proxmox.led.lock"
	restorePath = "/run/ugreen-nas-control-proxmox.fantest.json"
	controlPath = "/run/ugreen-nas-control-proxmox.control.json"
)

// controlHeaders are the models whose fan header is confirmed on hardware with this program: the DXP2800 drives its case
// fan on header 3 (fan test on a DXP2800 with Proxmox Backup Server). Other models stay with the chip's automatic mode.
// updateDir keeps a downloaded package until it is installed.
const updateDir = "/var/lib/ugreen-nas-control-proxmox/update"

// version is set at build time (Makefile, -X main.version=...).
var version = "dev"

// powerOnModels are the models for which the power-on setting may be written. The same models as the fan control.
var powerOnModels = map[string]bool{"DXP2800": true}

var controlHeaders = map[string]int{"DXP2800": 3}

// ledModels are the models whose LED controller was read on hardware with this program (chip identity 0xc5b2 at 0x3a on the SMBus
// I801): the DXP2800 has power, network and two bay LEDs. Writing starts only when it is switched on on the page.
var ledModels = map[string][]string{"DXP2800": {"power", "netdev", "disk1", "disk2"}}

// real is the machine: the reader, the probe made once at start and, with -monitor, the open chip.
type real struct {
	sensors.Reader
	probe sensors.Probe
	chip  *sensors.Chip
	disks *diskCache
	extra *poolJobCache // ZFS pools and Proxmox tasks, for the LEDs and MQTT
	ctrl  *control.Controller
	leds  *led.Manager
	mem   []sensors.Dimm

	powerErr *powerErrors
	panel    *panelCache
}

// bayCounts are the bays of the models the case drawings know; other machines show as many bays as SATA disks.
var bayCounts = map[string]int{"DXP2800": 2}

func (r real) Hardware() *sensors.Hardware {
	h := sensors.BuildHardware(r.Model(), r.disks.Get(), r.ATABays(), bayCounts[r.Model()], r.NetPorts(), r.mem)
	h.CPU, h.Threads = r.CPUInfo()
	r.FillTemps(&h)
	return &h
}

func (r real) LED() *led.Status {
	if r.leds == nil {
		return nil
	}
	st := r.leds.Status()
	return &st
}

func (r real) Identify(name string, on bool) error {
	if r.leds == nil {
		return errors.New("LED control is not available on this device")
	}
	return r.leds.Identify(name, on)
}

func (r real) ShutdownTest() error {
	if r.leds == nil {
		return errors.New("LED control is not available on this device")
	}
	return r.leds.ShutdownTest()
}

func (r real) Info() sensors.SysInfo { return r.SysInfo(r.Platform()) }

func (r real) Disks() []sensors.Disk { return r.disks.Get() }

func (r real) Control() *control.Status {
	if r.ctrl == nil {
		return nil
	}
	st := r.ctrl.Status()
	return &st
}

func (r real) Probe() sensors.Probe { return r.probe }

func (r real) Monitor() *sensors.Monitor {
	if r.chip == nil {
		return nil
	}
	m := r.chip.Snapshot()
	return &m
}

func (r real) Watchdog() *sensors.Watchdog {
	if r.chip == nil {
		return nil
	}
	w := r.chip.Watchdog()
	return &w
}

func (r real) PowerOn() *sensors.PowerOn {
	if r.chip == nil {
		return nil
	}
	p := r.chip.PowerOn()
	_, p.Settable = powerOnModels[r.Model()]
	if e := r.powerErr.Get(); e != "" {
		p.Error = e
	}
	return &p
}

func (r real) Panel() *panel.Buttons { return r.panel.Get() }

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
	demoModel := flag.String("demo-model", server.DefaultDemoModel, "with -demo: the model to show first (id of the catalogue, the page can switch)")
	demoPlatform := flag.String("demo-platform", "pbs", "with -demo: the Proxmox product to show first, pbs or pve (the page can switch)")
	superio := flag.Bool("probe-superio", false, "also read the Super-I/O chip ID and the fan monitor once through /dev/port")
	diag := flag.Bool("diag", false, "print one anonymised, read-only block for a bug report and exit")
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
	tlsCert := flag.String("tls-cert", "", "certificate file: serve HTTPS (needed for the page inside the Proxmox web interface)")
	tlsKey := flag.String("tls-key", "", "private key file for -tls-cert")
	authKind := flag.String("auth", "none", "login: none, pbs or pve (the Proxmox ticket cookie is checked against the local API)")
	authAPI := flag.String("auth-api", "", "the local Proxmox API for -auth (default https://127.0.0.1:8007 for pbs, :8006 for pve)")
	admins := flag.String("admin", "root@pam", "comma separated users that may change settings with -auth")
	insecure := flag.Bool("insecure-no-auth", false, "allow a listen address other than localhost without a login (do not)")
	updateFlag := flag.String("update", "on", "switch between the stable releases and the test channel from the About page: on or off (needs -auth, root@pam only)")
	repoFlag := flag.String("repo", update.CurrentRepo, "GitHub repository (owner/name) the updates come from")
	guiInst := flag.Bool("gui-install", false, "add the page to the Proxmox Backup Server web interface and switch the service to HTTPS with the Proxmox login")
	guiRem := flag.Bool("gui-remove", false, "take the page out of the web interface again")
	guiRef := flag.Bool("gui-refresh", false, "put the web interface entry back after a package update (run by the apt hook)")
	flag.Parse()
	*repoFlag = update.CanonicalRepo(*repoFlag)

	switch {
	case *diag:
		os.Exit(runDiag())
	case *guiInst:
		os.Exit(guiInstall())
	case *guiRem:
		os.Exit(guiRemove())
	case *guiRef:
		os.Exit(guiRefresh())
	}

	var authCfg *server.Auth
	switch *authKind {
	case "none":
	case "pbs", "pve":
		api := *authAPI
		if api == "" {
			api = map[string]string{"pbs": "https://127.0.0.1:8007", "pve": "https://127.0.0.1:8006"}[*authKind]
		}
		authCfg = &server.Auth{Kind: *authKind, API: api, Admins: strings.Split(*admins, ","), Logf: log.Printf}
		if err := authCfg.WaitSelfTest(2*time.Minute, 3*time.Second, time.Sleep, log.Printf); err != nil {
			log.Fatalf("login check: %v", err) // fail closed: never serve a login that lets everyone in
		}
	default:
		log.Fatalf("-auth must be none, pbs or pve")
	}
	if authCfg == nil && !*insecure && !loopback(*listen) {
		log.Fatalf("-listen %s is not localhost and there is no -auth: the page can change fan and LED settings. Use -auth, or -insecure-no-auth if you know what you do", *listen)
	}

	if *test || *restoreOnly {
		os.Exit(runFanTool(*test, *yes, *header, *pct, *secs, *cpuLimit))
	}

	store, err := config.Open(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	var src server.Source
	var extra *poolJobCache // nil in the demo
	var ctrlDone chan struct{}
	var ledShutdown func() // signals a shutdown on the power LED, when the LED control is there
	var demoState *server.DemoState
	if *demo {
		var err error
		if demoState, err = server.NewDemoState(*demoModel, *demoPlatform); err != nil {
			log.Fatal(err)
		}
		src = server.Demo{Start: time.Now(), State: demoState, Store: store}
	} else {
		r := sensors.System()
		pr := probe(r, *superio)
		if _, ok := ledModels[r.Model()]; ok && !*once {
			pr.LED = sensors.RetryLED(pr.LED, r.ProbeLED, time.Sleep, 2*time.Second, 8, log.Printf)
		}
		rl := real{Reader: r, probe: pr, disks: &diskCache{r: r}, mem: r.Memory()}
		rl.panel = &panelCache{spec: panel.ButtonsFor(r.Model())}
		rl.disks.Start(ctx, 15*time.Second)
		rl.extra = &poolJobCache{platform: r.Platform(), run: runTool}
		rl.extra.Start(ctx, 30*time.Second)
		extra = rl.extra
		if *monitor && !*once { // a probe run never takes the fan over
			chip, _, err := openChip()
			if err != nil {
				log.Printf("fan monitor not available: %v", err)
			} else {
				rl.chip = chip
				rl.powerErr = &powerErrors{}
				if powerOnModels[rl.Model()] {
					go keepPowerOn(ctx, chip, store, rl.powerErr)
				}
				if n, ok := controlHeaders[rl.Model()]; ok {
					h, _ := sensors.HeaderByNumber(n)
					if err := regstate.Restore(chip, controlPath); err == nil {
						log.Printf("restored the fan header left by an earlier run")
					} else if err != regstate.ErrNothing {
						log.Printf("could not restore the earlier fan state: %v", err)
					}
					rl.ctrl = control.New(chip, h, 25, controlPath, liveInputs{r: r, disks: rl.disks, skip: func() ([]string, int) { c := store.Get(); return c.ExcludeDisks, c.NVMeOffset }}, log.Printf)
					ctrlDone = make(chan struct{})
					go func() {
						defer close(ctrlDone)
						rl.ctrl.Run(ctx, func() control.Settings {
							c := store.Get()
							return control.Settings{Enabled: c.Control, Mode: c.Mode, MinPct: c.MinPct, Curve: c.Curve(), Limits: c.Limits, Deadband: c.Deadband, Quiet: c.Quiet}
						}, 2*time.Second)
					}()
					log.Printf("fan control available for %s (header %d); it is %s", rl.Model(), n, map[bool]string{true: "ON", false: "off"}[store.Get().Control])
				}
			}
		}
		if !*once {
			if names, ok := ledModels[rl.Model()]; ok && rl.probe.LED.Match {
				if mgr, sig, err := startLEDs(ctx, r, rl, names, store); err != nil {
					log.Printf("LED control not available: %v", err)
				} else {
					rl.leds, ledShutdown = mgr, sig
					log.Printf("LED control available for %s; it is %s", rl.Model(), map[bool]string{true: "ON", false: "off"}[store.Get().LED.Enabled])
				}
			}
		}
		src = rl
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
	rec := history.New(server.Capacity)
	if *demo {
		server.DemoHistory(rec, time.Now())
	}
	go func() {
		for range time.Tick(server.SampleInterval) {
			rec.Add(server.Sample(src, store.Get(), time.Now()))
		}
	}()
	rec.Add(server.Sample(src, store.Get(), time.Now()))
	var upd server.Updater
	if *demo {
		upd = server.NewDemoUpdaterFor(demoState)
	} else if fl := src.Platform(); fl == "pbs" || fl == "pve" {
		// Installing a package is for logged-in administrators only: without -auth the page can show the state but not switch.
		upd = &update.Manager{Current: version, Enabled: *updateFlag == "on" && authCfg != nil, TTL: 30 * time.Minute, Client: update.Client{
			Repo: *repoFlag, API: "https://api.github.com", Flavor: fl, Dir: updateDir, GuiState: guiState,
			Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
				return exec.CommandContext(ctx, name, args...).CombinedOutput()
			}}}
	}
	// Messages to Proxmox: a mail to root, which Proxmox turns into a notification of the type system-mail.
	var notifyFn func(subject, body string) error
	if *demo {
		notifyFn = func(string, string) error { return nil }
	} else {
		mail := notify.Mail{Bin: sendmailPath(), Run: func(stdin, name string, args ...string) error {
			cmd := exec.Command(name, args...)
			cmd.Stdin = strings.NewReader(stdin)
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("%s: %v: %s", name, err, strings.TrimSpace(string(out)))
			}
			return nil
		}}
		notifyFn = mail.Send
		w := &notify.Watcher{Send: mail.Send, MinGap: 10 * time.Minute, Log: log.Printf,
			Settings:  func() notify.Settings { return store.Get().Notify },
			Stalled:   func() bool { c := src.Control(); return c != nil && c.Stalled },
			Emergency: func() (bool, string) { return server.FanEmergency(src, store.Get()) }}
		go func() {
			for range time.Tick(10 * time.Second) {
				w.Tick()
			}
		}()
	}
	var pub *mqtt.Publisher
	if !*demo && !*once {
		pub = &mqtt.Publisher{
			Get:   func() (bool, mqtt.Settings) { m := store.Get().MQTT; return m.Enabled, m.Settings() },
			State: func() any { return buildMQTTState(src, store.Get(), version, extra, time.Now()) },
		}
		go pub.Run(ctx)
	}
	srv := &http.Server{Addr: *listen, Handler: server.Handler(src, store, web.Files, server.Options{Demo: *demo, DemoState: demoState, MQTT: pub, AllowedHosts: hosts, Auth: authCfg, History: rec, Version: version, Updater: upd, Notify: notifyFn})}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(sh)
	}()
	scheme := "http"
	if *tlsCert != "" {
		scheme = "https"
	}
	log.Printf("listening on %s://%s (demo=%v, monitor=%v, auth=%s)", scheme, *listen, *demo, *monitor, *authKind)
	var serveErr error
	if *tlsCert != "" {
		serveErr = srv.ListenAndServeTLS(*tlsCert, *tlsKey)
	} else {
		serveErr = srv.ListenAndServe()
	}
	if serveErr != nil && serveErr != http.ErrServerClosed {
		log.Print(serveErr)
	}
	stop()
	if ctrlDone != nil {
		<-ctrlDone // the controller hands the fan header back before the process ends
	}
	if ledShutdown != nil {
		ledShutdown()
	}
}

func runFanTool(test, yes bool, header, pct, secs int, cpuLimit float64) int {
	chip, closeFn, err := openChip()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot open the fan chip:", err)
		return 1
	}
	defer closeFn()
	if !test {
		done := false
		for _, p := range []string{restorePath, controlPath} {
			err := regstate.Restore(chip, p)
			if err == regstate.ErrNothing {
				continue
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, "restore:", p, err)
				return 1
			}
			fmt.Println("restored from", p)
			done = true
		}
		if !done {
			fmt.Println("nothing to restore")
		}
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

// ledInputs are the facts the LED status mode follows.
type ledInputs struct {
	r     sensors.Reader
	disks *diskCache
	extra *poolJobCache // ZFS and the Proxmox tasks; nil: none
	n     int
}

// Jobs is the state of the backup, sync and similar tasks, for the power LED.
func (l ledInputs) Jobs() led.Jobs {
	st := l.extra.Jobs()
	return led.Jobs{Running: st.Running, Failed: st.Failed}
}

func (l ledInputs) NetLink() *bool { return l.r.NetLink() }

// NetSpeed is the speed of the fastest port that has a link.
func (l ledInputs) NetSpeed() int {
	best := 0
	for _, p := range l.r.NetPorts() {
		if p.Link && p.SpeedMbit > best {
			best = p.SpeedMbit
		}
	}
	return best
}
func (l ledInputs) Now() time.Time { return time.Now() }

func (l ledInputs) Bays() []led.Bay {
	bays := make([]led.Bay, l.n)
	order := l.r.ATABays()
	for _, d := range l.disks.Get() {
		if n := order[d.Dev]; n >= 1 && n <= l.n {
			bays[n-1] = led.Bay{Present: true, TempC: d.TempC, Standby: d.Standby, Smart: d.Smart, Zfs: l.extra.Pool(d.Dev)}
		}
	}
	return bays
}

// ledSettings is what the LED manager gets from the config.
func ledSettings(c config.Config) led.Settings { return c.LEDSettings() }

// systemGoingDown says whether the system shuts down or reboots, not just this service stopping (an update restarts it).
func systemGoingDown() bool {
	out, _ := exec.Command("systemctl", "is-system-running").Output()
	if strings.TrimSpace(string(out)) == "stopping" {
		return true
	}
	jobs, _ := exec.Command("systemctl", "list-jobs", "--no-legend").Output()
	for _, t := range []string{"shutdown.target", "reboot.target", "poweroff.target", "halt.target", "kexec.target"} {
		if strings.Contains(string(jobs), t) {
			return true
		}
	}
	return false
}

// startLEDs runs the LED manager; the second result signals the shutdown on the power LED once the service stops.
func startLEDs(ctx context.Context, r sensors.Reader, rl real, names []string, store *config.Store) (*led.Manager, func(), error) {
	dev := r.I801Bus()
	if dev == "" {
		return nil, nil, fmt.Errorf("no SMBus I801 adapter")
	}
	bus, err := led.OpenBus(dev, 0x3a)
	if err != nil {
		return nil, nil, err
	}
	idxFirst := led.IdxFirstFor(r.Model(), r.SystemVersion())
	mgr := led.NewManager(led.NewController(bus, idxFirst), names, func() (func(), error) { return hw.Lock(ledLockPath) })
	in := ledInputs{r: r, disks: rl.disks, extra: rl.extra, n: 2}
	go func() {
		// the bus stays open until the process ends: the shutdown signal is written after this loop
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for {
			mgr.Step(ledSettings(store.Get()), in)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	signal := func() {
		if !systemGoingDown() {
			if c := store.Get().LED; c.Enabled && c.Shutdown.Enabled {
				log.Printf("stopping: the system is not shutting down (no systemctl job for shutdown or reboot), so the power LED gets no signal")
			}
			return
		}
		if err := mgr.SignalShutdown(ledSettings(store.Get()), in); err != nil {
			log.Printf("shutdown signal on the power LED failed: %v", err)
		} else if c := store.Get().LED; c.Enabled && c.Shutdown.Enabled {
			log.Printf("shutting down: the power LED signals it")
		}
	}
	return mgr, signal, nil
}

// sendmailPath finds sendmail (Postfix provides it on Proxmox); empty when there is none.
func sendmailPath() string {
	if p, err := exec.LookPath("sendmail"); err == nil {
		return p
	}
	for _, p := range []string{"/usr/sbin/sendmail", "/usr/lib/sendmail"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func loopback(addr string) bool {
	host := addr
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		host = addr[:i]
	}
	host = strings.Trim(host, "[]")
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}
