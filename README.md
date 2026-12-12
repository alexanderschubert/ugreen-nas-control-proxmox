# ugreen-nas-control-proxmox

Erster Prototyp: Lüfter- und LED-Steuerung für UGREEN-NAS unter **Proxmox VE 9** (Debian 13), als Ableger des Unraid-Plugins
[ugreen-nas-control](https://github.com/ugreen-nas-control/ugreen-nas-control).

> **Stand: 1.0.0 „Aurora“.** Der Dienst liest Sensoren, den LED-Controller und den Lüfterchip (IT8613E). Den Lüfter regelt er nur, wenn du
> es auf der Seite einschaltest ([docs/controller.md](docs/controller.md)), bisher nur auf dem **DXP2800**; sonst bleibt die Automatik des Chips.
> Die Front-LEDs schreibt er ebenfalls nur auf Wunsch ([docs/leds.md](docs/leds.md)), bisher nur auf dem DXP2800. Daneben gibt es den Einzeltest `-fan-test` ([docs/fan-test.md](docs/fan-test.md)).
> Auf Hardware belegt (DXP2800 mit Proxmox Backup Server): Lesen und der Einzeltest. Regler und LED-Schreiben sind nur mit simuliertem Chip getestet.

## Was drin ist

| Teil | Pfad | Inhalt |
|---|---|---|
| Kurven-Logik | `internal/curve` | Interpolation, Notfall-Grenzen, niedrigste Drehzahl; mit Tests |
| Einstellungen | `internal/config` | Modus, Kurve, Grenzen als JSON, atomar geschrieben, validiert |
| Sensoren | `internal/sensors` | DMI-Modell, CPU-Temperatur (hwmon), Platten (`lsblk`, `smartctl -n standby`), Lüfterchip (hwmon), I2C-Zustand |
| Dienst | `internal/server`, `cmd/ugreen-nas-proxmox` | HTTP-API und Weboberfläche, ein statisches Go-Binary ohne Abhängigkeiten |
| Oberfläche | `web/` | eine Seite aus HTML, CSS und JS ohne Build-Schritt, hell und dunkel |
| Paket | `packaging/` | systemd-Unit und `.deb`-Bau |
| Doku | `docs/` | Architektur und Spike-Checkliste für den ersten Test auf echter Hardware |

## Ausprobieren (ohne Hardware, ohne Root)

```bash
make demo
```

Dann `http://127.0.0.1:8444` öffnen. Die Zahlen sind erfunden und bewegen sich leicht.

## In der PBS-Oberfläche

`ugreen-nas-proxmox -gui-install` legt die Seite als Eintrag „UGREEN NAS Control“ in die Backup-Server-Oberfläche, mit der Proxmox-Anmeldung davor. Noch nicht auf einem Backup Server bestätigt: [docs/gui.md](docs/gui.md).

## Bauen und testen

```bash
make test
make deb
```

`make deb` erzeugt je Produkt ein Paket in `build/`. Die Releases haben dieselben zwei Dateien:

| Produkt | Paket |
|---|---|
| Proxmox Backup Server | `ugreen-nas-control-pbs_<Version>_amd64.deb` |
| Proxmox VE | `ugreen-nas-control-pve_<Version>_amd64.deb` |

Beide hängen vom jeweiligen Produkt ab (`proxmox-backup-server`, `pve-manager`) und schließen sich gegenseitig aus.

**Backup Server:**

```bash
apt install ./ugreen-nas-control-pbs_<Version>_amd64.deb
systemctl enable --now ugreen-nas-control-proxmox
ugreen-nas-proxmox -gui-install
systemctl restart ugreen-nas-control-proxmox
```

**Proxmox VE:** die Seite läuft auf `https://<Host>:8444` hinter der Proxmox-Anmeldung, ein Eintrag in der Oberfläche fehlt noch und die Anmeldung ist noch nicht auf einem PVE bestätigt.

```bash
apt install ./ugreen-nas-control-pve_<Version>_amd64.deb
systemctl enable --now ugreen-nas-control-proxmox
```

## API

| Aufruf | Antwort |
|---|---|
| `GET /api/status` | Modell, CPU, Platten, Lüfter, I2C-Zustand, aktive Einstellungen und die Entscheidung der Kurve |
| `GET /api/config` | die Einstellungen |
| `POST /api/config` | Einstellungen setzen; ungültige Werte und unbekannte Felder geben 400 |

## Mitmachen

Beiträge laufen über `next`: [.github/CONTRIBUTING.md](.github/CONTRIBUTING.md), Ablauf und Releases in [docs/releasing.md](docs/releasing.md).

## Nächste Schritte

1. Spike auf einem PVE-9-Node: [docs/spike-checklist.md](docs/spike-checklist.md).
2. Lüfterchip schreiben (IT8613E, EC), erst nach dem Spike und mit Wiederherstellung der BIOS-Werte.
3. LED-Controller über I2C, danach der Statusmodus aus `smartctl` und ZFS.
4. Aufgaben im PVE-Task-System anlegen und einen Link aus der PVE-Oberfläche setzen.

Dank: Registerkarte und Lesewege des IT8613E (Köpfe, Tacho, Duty, Control) stammen aus dem Unraid-Plugin
[ugreen-nas-control](https://github.com/ugreen-nas-control/ugreen-nas-control) (MIT) und sind dort belegt; das LED-Protokoll baut auf
[miskcoo/ugreen_leds_controller](https://github.com/miskcoo/ugreen_leds_controller) auf. Der Code hier ist neu geschrieben.

## Lizenz und Herkunft

MIT, siehe [LICENSE](LICENSE) (Copyright wie im Originalprojekt). Das Originalprojekt steht ebenfalls unter MIT, und Code daraus darf übernommen
werden, wenn der Lizenzhinweis erhalten bleibt. Wie der Rest des Originals nach und nach hierher kommt, steht in
[docs/porting-plan.md](docs/porting-plan.md).
