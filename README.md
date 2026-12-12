# ugreen-nas-control-proxmox

Lüfter- und LED-Steuerung für UGREEN-NAS unter **Proxmox Backup Server** und **Proxmox VE** (Debian 13), als Ableger des Unraid-Plugins
[ugreen-nas-control](https://github.com/ugreen-nas-control/ugreen-nas-control). Ein Dienst, eine Seite im Design des Plugins, im Backup Server
direkt in der Oberfläche.

## Stand (Version 1.0.0)

| Teil | Status |
|---|---|
| Sensoren lesen (Modell, CPU, Platten, Lüfterchip IT8613E, LED-Controller) | auf dem DXP2800 mit Proxmox Backup Server 4.2 belegt |
| Einzeltest für den Lüfter (`-fan-test`) | auf dem DXP2800 belegt, Werte werden zurückgeschrieben |
| Seite und Kachel im Backup Server, Anmeldung über Proxmox | auf dem DXP2800 belegt |
| Lüfterregler ([docs/controller.md](docs/controller.md)) | nur mit simuliertem Chip getestet, standardmäßig aus |
| Front-LEDs ([docs/leds.md](docs/leds.md)) | nur mit simuliertem Chip getestet, standardmäßig aus |
| Paket für Proxmox VE | gebaut, auf keinem PVE getestet; noch kein Eintrag in der PVE-Oberfläche |

Unterstützt ist bisher nur das **DXP2800**; andere Modelle lesen Werte, schreiben aber nichts. Regler und LEDs schreiben nur, wenn du sie auf der Seite
einschaltest. Ergebnisse echter Geräte stehen in [docs/test-log.md](docs/test-log.md).

## Installation

Jedes Release hat je Produkt ein Paket, [Releases](https://github.com/alexanderschubert/ugreen-nas-control-proxmox/releases):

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

Danach erscheint „UGREEN NAS Control“ im Baum, als Knopf im Kopf und als Kachel auf dem Dashboard (Strg+F5). Der Dienst läuft über HTTPS auf
Port 8444 mit dem Zertifikat des Servers, nur angemeldete Proxmox-Benutzer sehen die Seite und nur `root@pam` darf Einstellungen ändern
([docs/gui.md](docs/gui.md)). `ugreen-nas-proxmox -gui-remove` nimmt alles wieder heraus.

**Proxmox VE:**

```bash
apt install ./ugreen-nas-control-pve_<Version>_amd64.deb
systemctl enable --now ugreen-nas-control-proxmox
```

Die Seite läuft auf `https://<Host>:8444` hinter der Proxmox-Anmeldung.

## Ausprobieren (ohne Hardware, ohne Root)

```bash
make demo
```

Dann `http://127.0.0.1:8444` öffnen. Die Zahlen sind erfunden und bewegen sich leicht.

## Bauen und testen

```bash
make test
make deb VERSION=1.0.0
```

`make deb` baut beide Pakete nach `build/`. Aufbau und Rezepte: [docs/development.md](docs/development.md), Architektur: [docs/architecture.md](docs/architecture.md).

## API

| Aufruf | Antwort |
|---|---|
| `GET /api/status` | Modell, CPU, Platten, Lüfter, I2C-Zustand, aktive Einstellungen und die Entscheidung der Kurve |
| `GET /api/config` | die Einstellungen |
| `POST /api/config` | Einstellungen setzen; ungültige Werte und unbekannte Felder geben 400 |

## Mitmachen

Beiträge laufen über `next`, stabile Stände kommen nach `main`: [.github/CONTRIBUTING.md](.github/CONTRIBUTING.md), Ablauf und Releases in
[docs/releasing.md](docs/releasing.md). Weitere Dokumente: [docs/README.md](docs/README.md).

## Als Nächstes

1. Regler und LEDs auf dem DXP2800 prüfen und ins Testprotokoll eintragen.
2. Eintrag in der PVE-Oberfläche und Test auf einem Proxmox VE.
3. Weitere Seiten des Plugins übernehmen ([docs/porting-plan.md](docs/porting-plan.md)): Verlauf, Sicherheitsgrenzen, MQTT, Frontpanel, Sprachen.

## Dank

Die Registerkarte und die Lesewege des IT8613E (Köpfe, Tacho, Duty, Control) stammen aus dem Unraid-Plugin
[ugreen-nas-control](https://github.com/ugreen-nas-control/ugreen-nas-control) (MIT) und sind dort belegt; das LED-Protokoll baut auf
[miskcoo/ugreen_leds_controller](https://github.com/miskcoo/ugreen_leds_controller) auf. Seite und Zeichnungen des Gehäuses sind aus dem Plugin übernommen.

## Lizenz und Herkunft

MIT, siehe [LICENSE](LICENSE) (Copyright wie im Originalprojekt). Das Originalprojekt steht ebenfalls unter MIT, und Code daraus darf übernommen
werden, wenn der Lizenzhinweis erhalten bleibt.
