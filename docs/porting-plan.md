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

## Was vom Plugin noch fehlt

Verglichen mit dem Unraid-Plugin (Seitenleiste „Cockpit, Lüfter, LEDs, System“ und seine Befehle). Die Hardware ist dieselbe; es ändern sich Betriebssystem, Plattenquelle, Meldungen und Oberfläche. ✓ vorhanden, ◐ teilweise, ○ fehlt.

| Bereich | Stand | Was in Proxmox fehlt | Original |
|---|---|---|---|
| Gehäuse und Modelle | ✓ | Zeichnungen und Beispieldaten aller Modelle da; Schreibzugriff (Lüfter, LEDs) nur für den DXP2800 freigegeben | `web/models`, `internal/nasctl/models.go` |
| Lüfter | ◐ | Kurven je Lüfterkopf und je Eingang, Eingangsquellen (CPU, Platten, Chip), Anlaufimpuls und Mindestdrehzahl je Lüfter; Totband, Ruhezeit und Profile (Export, Import) sind da, siehe [controller.md](controller.md), Probe-Assistent für unbekannte Verdrahtung, weitere Modelle und Chips (EC des DXP4800 GT, iDX6011 Pro) | `internal/fan` |
| Sicherheit | ◐ | NVMe-Versatz, Hysterese; zwei Notfall-Grenzen gibt es | `internal/fan` |
| Watchdog | ◐ | Zustand lesen und anzeigen ist da, siehe [watchdog.md](watchdog.md); es fehlen das Füttern (sicherheitsrelevant, erst nach einem Test am Gerät) und der EC-Watchdog des DXP4800 GT und iDX6011 Pro | `internal/fan/*watchdog*` |
| LEDs | ◐ | Helligkeit je LED, Effekte Regenbogen und Temperatur samt Geschwindigkeit und Richtung, Netzwerk-LED nach Verkehr, Test-Knopf, weitere Controller (CS201x des DXP2800 GT, DXP480T Plus) | `internal/led` |
| LED-Zustände für Proxmox | ◐ | ZFS (Scrub, Resilver, Ausfall), SMART und Aufgaben (Power-LED) sind da, siehe [leds.md](leds.md); es fehlen Aktivität je Schacht und ein Zustand für Pools mit Fehlerzählern | eigene Quelle statt `disks.ini` |
| MQTT | ◐ | Zustand an einen Broker ist da, siehe [mqtt.md](mqtt.md); es fehlen die Befehle über `cmd` (Neustart, Herunterfahren), Netzwerkraten, Speicherplatz der Pools | `internal/mqtt` |
| Einschalten nach Stromausfall | ◐ | Anzeige und Setzen (mit Neuschreiben nach dem BIOS-Reset, nur DXP2800) sind da, siehe [power-on.md](power-on.md); es fehlen die Freigabe weiterer Modelle und die Chips außer dem IT8613E | `internal/fan/acloss*.go` |
| Frontpanel | ◐ | Tasten lesen ist da, siehe [panel.md](panel.md); es fehlen die Power-Taste, die herunterfährt, und der Signalton | `internal/panel` |
| Sprachen | ○ | sieben Sprachen; die Oberfläche ist nur deutsch | `web/src/features/nas/i18n` |
| Befehlszeile | ◐ | Die Diagnose ist da (`-diag`, siehe [diagnostics.md](diagnostics.md)); es fehlen `ugreen-nas-ctl` mit seinen Unterbefehlen und die Tiefen-Suche (`--full-scan`) | `internal/nasctl` |
| Meldungen | ◐ | Mail an root bei Lüfterstillstand und Notfall; Power-LED bei offenen Meldungen fehlt | eigene Quelle |

Die Teile im Original, die an Unraid hängen (Array, Parity, Docker, Plugin-Updates, `.plg`), entfallen.

## Reihenfolge

Jeder Punkt ein PR (oder mehrere), nach den Regeln des Repos: Schreibzugriff standardmäßig aus, mit Untergrenze, Zustand auf tmpfs, Rückgabe bei jedem Ende, Label `needs hardware test`, bis ein Gerät es bestätigt.

1. **LED-Zustände für Proxmox** (ZFS, SMART, Aufgabenfehler): reine Software auf dem vorhandenen LED-Weg; ZFS, SMART und die Aufgaben sind da, die Aktivität je Schacht fehlt.
2. **MQTT**: der Zustand geht an den Broker (nur lesend); die Befehle über `cmd` folgen später und bleiben standardmäßig aus.
3. **Lüfter**: Feinheiten ohne Hardware (Zeitplan, Profile, Hysterese), dann Eingangsquellen und Köpfe, dann Probe-Assistent und weitere Modelle.
4. **Watchdog**: erst den Zustand anzeigen (da), dann füttern.
5. **Einschalten nach Stromausfall** (da, siehe [power-on.md](power-on.md)) und **Frontpanel** (Tasten lesen da, siehe [panel.md](panel.md)).
6. **Sprachen** und **Befehlszeile**.

Für die Übernahme gilt weiter: Der Code des Originals (MIT) kommt mit Herkunft in der Commit-Nachricht; der verifizierte Pfad des DXP2800 darf dabei nicht brechen, jeder Schritt läuft mit den Tests des Originals.
