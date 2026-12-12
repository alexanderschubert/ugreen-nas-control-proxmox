# Development

## Layout

```
cmd/ugreen-nas-proxmox/   the binary: flags, wiring, signals
internal/curve/           temperature to fan speed (pure)
internal/config/          settings and their file
internal/sensors/         DMI, hwmon, disks, I2C and Super-I/O reads, the IT8613E monitor
internal/regstate/        saved registers and putting them back
internal/control/         the fan controller
internal/fantest/         the one-shot fan test
internal/led/             LED frames, controller and status/manual/night manager
internal/hw/              /dev/port, SMBus word read, lock file
internal/server/          API, request guard, demo source
web/                      the page (HTML, CSS, JS, embedded into the binary); web/vendor is generated from the Unraid plugin
packaging/                systemd unit and .deb build
docs/                     these documents
.changes/                 changelog fragments
```

## Recipes

| Command | What it does |
|---|---|
| `make test` | gofmt check, `go vet`, all tests |
| `make demo` | the page with made-up numbers on `127.0.0.1:8444`, no hardware, no root |
| `make build` | static binary in `build/` |
| `make deb` | `.deb` in `build/` |
| `scripts/vendor-plugin-ui.sh <checkout>` | refreshes `web/vendor` from the Unraid plugin (needs bun), see [web-ui.md](web-ui.md) |

## Testing on a real NAS

Sequentially, one change at a time. Verify that the registers are restored after every write test (`curl .../api/status`, the page's live table), name the
model, the BIOS and the artifact you tested, and say whether you saw the effect (fan speed, LED colour) or only read it back. The spike steps are in
[spike-checklist.md](spike-checklist.md), results go to [test-log.md](test-log.md).

## Adding a write path

Off by default, a floor, state kept in memory and in a file under `/run`, hand-back on every exit (switch off, error, stall, shutdown, crash through
`ExecStopPost`), tests with a fake chip that fail on an unexpected write. See [controller.md](controller.md) and [leds.md](leds.md).

## Code from the Unraid plugin

[porting-plan.md](porting-plan.md).
