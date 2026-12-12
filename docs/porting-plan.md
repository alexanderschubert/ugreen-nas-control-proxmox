# Plan: Code aus dem Originalprojekt übernehmen

Das Originalprojekt ([ugreen-nas-control](https://github.com/ugreen-nas-control/ugreen-nas-control)) ist MIT-lizenziert. Der Code darf übernommen und
für Proxmox VE und Proxmox Backup Server angepasst werden, mit erhaltenem Lizenzhinweis (`LICENSE`).

Bisher ist der Prototyp neu geschrieben, mit den Registerwerten und Sicherheitsregeln des Originals als Vorlage. Als Nächstes wird das Original
in Schritten übernommen. Welche Teile eng an Unraid hängen, zeigt die Spalte „Anpassung“.

| Original | Übernahme | Anpassung für Proxmox/PBS |
|---|---|---|
| `internal/hw` (Ports, Sperre, DMI) | direkt | Testschalter `UGREEN_*` und `testenv` beibehalten oder streichen |
| `internal/fan/ite*.go`, `fans.go`, `caps.go` | direkt | wenig |
| `internal/fan/probe*.go` (Lüfter-Probe) | ersetzt `internal/fantest` | Pause-Datei und Daemon-Kopplung auf systemd |
| `internal/fan/daemon*.go`, `config*.go`, `history*.go` | der eigentliche Regler | Pfade (`/boot/config`), Statusdateien (`/var/run`), Unraid-Benachrichtigung |
| `internal/fan/drive.go`, `inputs*.go` | Plattentemperaturen | `disks.ini` durch `lsblk`/`smartctl`/ZFS ersetzen |
| `internal/led/chip`, `ledctl` | LED-Schreiben und Statusmodus | Statusquelle statt `disks.ini`, Nachtmodus, Warnungen über PBS/PVE |
| `internal/mqtt` | direkt | Pfade und Konfiguration |
| `web/src` (TypeScript, Bun) | Oberfläche | PHP-API (`api.php`) durch die Go-API ersetzen; Stack ist TypeScript auf Bun |
| `plugin/` (`.plg`) | entfällt | `.deb` und systemd statt Unraid-Paket |

Reihenfolge: (1) `hw` und `fan/ite*` übernehmen und die eigenen Kopien in `internal/sensors` ablösen, (2) die Probe statt `fantest`,
(3) den Regler mit Kurven und Sicherheitsgrenzen, (4) LEDs, (5) die Oberfläche aus `web/src`.
Jeder Schritt bleibt ein Commit und läuft mit den Tests des Originals.
