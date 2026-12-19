<div align="center">

<img src="web/logo-readme.svg" alt="UGREEN NAS Control for Proxmox" width="120">

# Proxmox on UGREEN. Fans, LEDs, status. Done right.

**Fans. LEDs. Live case view. Sensors. One service. No kernel module.**

Your UGREEN NAS is not a generic box. It deserves more than generic defaults.<br>
This service is the bridge, for Proxmox Backup Server and Proxmox VE.

[![Proxmox Backup Server](https://img.shields.io/badge/Proxmox%20Backup%20Server-4.x-e57000)](#install)
[![Proxmox VE](https://img.shields.io/badge/Proxmox%20VE-9.x%20(untested)-e57000)](#install)
[![License: MIT](https://img.shields.io/github/license/ugreen-nas-control/ugreen-nas-control-proxmox?color=lightgrey)](LICENSE)

**[Releases](https://github.com/ugreen-nas-control/ugreen-nas-control-proxmox/releases)** · [Live demo](https://ugreen-nas-control.github.io/ugreen-nas-control-proxmox/) · [Install](#install) · [Models](#your-model-your-status) · [Help](#help) · [All docs](docs/README.md)

</div>

A port of the Unraid plugin [ugreen-nas-control](https://github.com/ugreen-nas-control/ugreen-nas-control) to Proxmox. Same hardware knowledge, same design, one static Go binary and a systemd service instead of a plugin.

## What it does

UGREEN builds its boxes with their own fan controllers and LED chips. Proxmox does not know them. This service does, and adds a page that looks like the plugin's, a tile on the Backup Server dashboard and a few commands.

- **Case view.** Your box as it is: bays with drive temperatures and LED colours, rear ports, M.2, RAM. The same drawings as the plugin.
- **Fan curves.** Presets or your own curve, measured rpm, full speed when too hot, the chip's automatic mode back if the service stops. Off until you switch it on. [More on fans →](docs/controller.md) · [One-shot fan test →](docs/fan-test.md)
- **LEDs that say something.** Colours and effects per LED: status mode, manual colours, the network LED by link speed, night mode with a badge, a drive status page with an Identify button for the bays. Off until you switch it on. [More on LEDs →](docs/leds.md)
- **Inside the Proxmox web interface.** On the Backup Server the page appears as "UGREEN NAS Control" in the tree, as a button in the header and as a tile on the dashboard, behind the Proxmox login; only `root@pam` may change settings. [More on the web interface →](docs/gui.md)
- **Sensors and history.** CPU, board, graphics, SSD, network card and disk temperatures (sleeping disks stay asleep), the fan chip, the LED controller, the last 24 hours of fan speed and temperatures, light and dark that follow the system. [Web page →](docs/web-ui.md)
- **Updates from the page.** The About page shows the version and switches between the stable releases and the test channel `next` and back, with a progress display. [Updates →](docs/updates.md)
- **Feedback.** A page that says what works on your device and opens a pre-filled GitHub issue.

Not ported yet: the hardware watchdog, MQTT, the front panel, alerts and the shutdown signal on the power LED, the temperature unit, languages. The list and the plan are in [docs/porting-plan.md](docs/porting-plan.md).

## Your model. Your status.

Runs on x86 UGREEN NAS with Proxmox Backup Server 4 or Proxmox VE 9 (Debian 13). The ARM-based models cannot run Proxmox. Every status below is linked to its evidence in [docs/test-log.md](docs/test-log.md).

| Model | Read | Fan test | Web page | Fan controller | LEDs |
|---|---|---|---|---|---|
| DXP2800 | ● PBS 4.2 | ● PBS 4.2 | ● PBS 4.2 | ○ simulated chip only | ◐ PBS 4.2, details open |
| other UGREEN models | ○ expected to read | not supported | ○ expected | not supported | not supported |

● verified on a device · ◐ used on a device and reported to work, single steps not recorded ([test log](docs/test-log.md)) · ○ not yet. Other models read their values but write nothing until a model is added and tested.

Your model is missing? Open an [issue](https://github.com/ugreen-nas-control/ugreen-nas-control-proxmox/issues/new/choose) with the output of `ugreen-nas-proxmox -probe-once`.

## Install

Every release has one package per product: [Releases](https://github.com/ugreen-nas-control/ugreen-nas-control-proxmox/releases).

| | Product | Package |
|---|---|---|
| <img src="web/logo-pbs.svg" alt="PBS" width="64"> | Proxmox Backup Server | `ugreen-nas-control-pbs_<version>_amd64.deb` |
| <img src="web/logo-pve.svg" alt="PVE" width="64"> | Proxmox VE | `ugreen-nas-control-pve_<version>_amd64.deb` |

Each depends on its product (`proxmox-backup-server`, `pve-manager`) and they exclude each other.

**Proxmox Backup Server:**

```bash
apt install ./ugreen-nas-control-pbs_<version>_amd64.deb
systemctl enable --now ugreen-nas-control-proxmox
ugreen-nas-proxmox -gui-install
systemctl restart ugreen-nas-control-proxmox
```

Reload the web interface (Ctrl+F5): "UGREEN NAS Control" is in the tree, the header and the dashboard. The service serves HTTPS on port 8444 with the server's certificate. `ugreen-nas-proxmox -gui-remove` takes everything out again.

**Proxmox VE** (the service runs on a DXP2800; the entry in the web interface is a header button, not confirmed yet):

```bash
apt install ./ugreen-nas-control-pve_<version>_amd64.deb
systemctl enable --now ugreen-nas-control-proxmox
ugreen-nas-proxmox -gui-install
systemctl restart ugreen-nas-control-proxmox
```

The page is on `https://<host>:8444` behind the Proxmox login. `-gui-install` adds a button "UGREEN NAS Control" to the header of the web interface (reload with Ctrl+F5); `-gui-remove` takes it out again.

Update: on the About page of the service ("Aktualisierung und Kanal"), or install the new package by hand; settings are kept. The test channel (latest head of `next`, not for production) is the prerelease `next-channel`. [Branches and releases →](docs/releasing.md)

Try it without hardware or root: `make demo`, then open `http://127.0.0.1:8444`. The numbers are made up.

## Help

[GitHub issues](https://github.com/ugreen-nas-control/ugreen-nas-control-proxmox/issues/new/choose) · [Which channel for what](.github/CONTRIBUTING.md) · [First test on a node](docs/spike-checklist.md)

The project takes no money. It needs test reports and test hardware, above all for the fan controller, the LEDs and Proxmox VE.

## More

[All documents](docs/README.md) · [Architecture](docs/architecture.md) · [Development](docs/development.md) · [Contributing](.github/CONTRIBUTING.md) · [Changelog](CHANGELOG.md)

## Credits

The register map and read paths of the fan chip (IT8613E), the safety rules, the design and the case drawings come from the Unraid plugin [ugreen-nas-control](https://github.com/ugreen-nas-control/ugreen-nas-control) (MIT), maintained by [Jens Thomas](https://github.com/j3n57h0m45) and [Alexander Schubert](https://github.com/alexanderschubert), and from the work of its testers. The LED protocol builds on [miskcoo](https://github.com/miskcoo/ugreen_leds_controller), and UGREEN's [published driver sources](https://github.com/ugreen-opensource) helped. Details and licenses: [docs/porting-plan.md](docs/porting-plan.md).

## License

[MIT](LICENSE), the same license and copyright holders as the Unraid plugin: Alexander Schubert and the UGREEN NAS Control contributors. This project is a sister project of the plugin, maintained by one of its maintainers; it is tested in a private repository first and is meant to move to the [ugreen-nas-control organization](https://github.com/ugreen-nas-control) once it works. UGREEN and Proxmox are trademarks of their owners; this project is not affiliated with either. Use at your own risk: fan and LED writing is off until you switch it on, and the fan chip goes back to automatic when the service stops.
