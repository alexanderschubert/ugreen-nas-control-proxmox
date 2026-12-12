# Architektur

```
Browser ──HTTP──> ugreen-nas-proxmox (Go, systemd, 127.0.0.1:8444)
                    ├─ web/        eingebettete Seite (go:embed)
                    ├─ internal/server    /api/status, /api/config
                    ├─ internal/curve     Temperatur → Lüfterleistung
                    ├─ internal/config    /etc/ugreen-nas-control/config.json
                    └─ internal/sensors   liest /sys, /proc, /dev, lsblk, smartctl
```

- Ein Prozess, keine Laufzeit-Abhängigkeiten außer `lsblk` und `smartctl` (Pakete `util-linux`, `smartmontools`).
- Alle Pfade (`/sys`, `/dev`, `/proc`) und der Aufruf externer Programme stecken in `sensors.Reader`; Tests zeigen auf einen Fake-Baum.
- `server.Source` ist die Naht zwischen Hardware und Seite: `sensors.Reader` für die Maschine, `server.Demo` für `-demo`.
- Die Entscheidung (`curve.Target`) ist rein und getestet: ein nicht lesbares CPU-Thermometer oder eine erreichte Notfall-Grenze
  gibt 100 %, sonst folgt die Kurve der heißeren von CPU und Platten, nie unter der niedrigsten Drehzahl.
- `FanDecision.Applied` ist im Prototyp immer `false`.

## Entscheidungen

- **Eigene Seite statt PVE-Patch.** Ein Eintrag in der PVE-Oberfläche bräuchte einen Patch von `pvemanagerlib.js`, der bei jedem
  Update bricht. Die Seite läuft auf eigenem Port; ein Link aus PVE ist ein späterer Schritt.
- **Nur localhost.** Es gibt keine Anmeldung. Das ist erst vertretbar, wenn kein Schreibzugriff auf Hardware möglich ist oder
  eine Anmeldung davor sitzt.
- **Kein Build-Schritt für die Oberfläche.** Der Prototyp soll ohne Node oder Bun bauen.
