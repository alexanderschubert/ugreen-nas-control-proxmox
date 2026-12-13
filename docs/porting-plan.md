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

## Seiten und Funktionen des Plugins: Stand in Proxmox

Verglichen mit der Oberfläche des Unraid-Plugins (Seitenleiste „Cockpit, Lüfter, LEDs, System“). ✓ vorhanden, ◐ teilweise, ○ fehlt. Stand: Version 1.1.0.

| Seite im Plugin | Stand | Was in Proxmox fehlt |
|---|---|---|
| Übersicht, Gehäuse | ✓ | weitere Modelle (nur DXP2800 gezeichnet), Zeichnungen pro Modell; Karte „Watchdog“ |
| Sensoren | ✓ | |
| Lüfter (Kurven) | ◐ | Kurven je Lüfterkopf und je Eingang, Eingangsquellen (CPU, Platten, Chipeingänge), Zeitplan, Feinabstimmung, Ruhezeiten, Profile (Export/Import), Lüfter-Probe mit Zuordnung unbekannter Verdrahtung |
| Verlauf | ✓ | Verlauf je Lüfterkopf (jetzt der Gehäuselüfter) |
| Sicherheit | ◐ | zwei Notfall-Grenzen gibt es; es fehlen NVMe-Versatz, Hysterese, Watchdog-Fütterung |
| LED-Übersicht | ◐ | Farbe, Effekt Statisch/Atmen/Blinken/Aus, Netzwerk-LED nach Geschwindigkeit, Vorschau. Es fehlen: Helligkeit je LED, Effekte Regenbogen und Temperatur samt Geschwindigkeit und Richtung, Netzwerk-LED nur Link oder Verkehr, Test-Knopf |
| Laufwerksstatus | ◐ | Tabelle, Identifizieren, Legende da; es fehlen SMART-Warnungen, Standby-Optionen, Anzeige bei Scrub/Resilver (ZFS), Fehlerfarbe, Blinken bei Aktivität |
| Nachtmodus | ✓ | |
| Herunterfahren und Neustart | ✓ | Signal der Power-LED, Testen; noch nicht auf dem Gerät bestätigt |
| Hinweise | ◐ | Meldungen an Proxmox (Lüfter steht, Notfall) als Mail an root, siehe [notifications.md](notifications.md); fehlt: Power-LED bei offenen Meldungen (PBS-Aufgabenfehler) |
| Frontpanel | ○ | Tasten und Signalton |
| Einstellungen | ◐ | Lüftersteuerung, Farbschema, Einheit °C/°F da; es fehlen Sprache, Einschalten nach Stromausfall, MQTT |
| Feedback | ✓ | |
| Über | ✓ | Aktualisierung und Kanal (stable/next) sind dazugekommen |
| Sprachen | ○ | sieben Sprachen, jetzt nur Deutsch |
| MQTT | ○ | Status an Home Assistant, nur lesen |
| Modelle | ◐ | nur DXP2800; andere Modelle lesen Werte, schreiben nichts |
