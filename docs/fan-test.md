# Lüfter-Einzeltest

Der einzige Befehl, der in den Lüfterchip schreibt. Er läuft nie von selbst, nur auf diesen Aufruf, und stellt am Ende die
ursprünglichen Registerwerte zurück.

```bash
ugreen-nas-proxmox -fan-test -yes-write -header 3 -pct 40 -seconds 20
```

| Flag | Bedeutung |
|---|---|
| `-yes-write` | bestätigt, dass in den Chip geschrieben wird; ohne das Flag passiert nichts |
| `-header` | Lüfteranschluss 2, 3 oder 4 (1 und 5 sind im Unraid-Projekt unbestätigt oder ohne PWM) |
| `-pct` | Leistung, mindestens 25 % |
| `-seconds` | Dauer, 5 bis 120 |
| `-cpu-limit` | Abbruch ab dieser CPU-Temperatur, Standard 75 °C |

## Ablauf und Schutz

Die Regeln folgen der Lüfter-Probe des Unraid-Plugins (`probe.go`):

1. Liest Steuer- und Duty-Register und die Drehzahl des Anschlusses. Dreht der Lüfter vorher nicht (0 U/min), wird **nichts** geschrieben.
2. Legt eine Wiederherstellungsdatei an (`/run/ugreen-nas-control-proxmox.fantest.json`), erst danach wird geschrieben.
3. Schaltet den Anschluss bei Bedarf von automatisch auf manuell und setzt die Leistung.
4. Prüft jede Sekunde: CPU-Temperatur lesbar und unter dem Limit, Lüfter dreht. Zwei Mal 0 U/min hintereinander, eine zu heiße oder nicht lesbare CPU
   und Strg-C oder SIGTERM brechen ab.
5. **Bei jedem Ende** werden Duty- und Steuerregister zurückgeschrieben und gegengelesen; Abweichungen werden gemeldet. Die Datei wird nur nach geglückter Wiederherstellung gelöscht.

Wurde der Test hart beendet (Stromausfall, `kill -9`), bleibt die Datei liegen. Ein neuer Test lehnt dann ab, bis du zurückstellst:

```bash
ugreen-nas-proxmox -fan-restore
```

Ein Neustart des Geräts stellt den Chip ohnehin auf die BIOS-Werte zurück. Die Wiederherstellungsdatei liegt auf tmpfs und verschwindet dabei.

## Vorher

- Kein Backup-Job und keine Last auf dem Gerät.
- Kein anderes Lüfter- oder LED-Tool auf demselben Chip (zwei Schreiber lassen die Drehzahl springen).
- Den Dienst kannst du laufen lassen: Lesen und Schreiben teilen sich eine Sperrdatei, der Dienst liest nur.

## Was du sehen solltest

Die Seite zeigt unter „IT8613E live“, wie der Anschluss auf „manuell“ und die gewählte Leistung wechselt, die Drehzahl steigt, und
nach dem Test wieder auf „automatisch“ zurückgeht.
