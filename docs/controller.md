# Lüfterregler

Der Dienst regelt einen Lüfteranschluss des IT8613E nach der Kurve der Seite. Er folgt dem Daemon des Unraid-Plugins (MIT):

- **Takt:** alle 2 Sekunden.
- **Eingang:** die heißere von CPU und heißester Platte (Platten werden im Hintergrund alle 15 Sekunden gelesen, `smartctl -n standby` weckt keine schlafende Platte).
- **Hoch sofort, runter langsam:** Mehr Leistung gilt sofort, weniger höchstens 2 % pro Takt, damit der Lüfter nicht pendelt.
- **Untergrenze:** nie unter 25 % (Modellgrenze des DXP2800 im Unraid-Projekt) und nie unter „Niedrigste Drehzahl“ der Seite.
- **Notfall:** CPU nicht lesbar, CPU- oder Platten-Grenze erreicht ergibt 100 %.
- **Stillstand:** Meldet der Lüfter bei mindestens 20 % acht Takte lang 0 U/min, gibt der Regler ihn an die Automatik des Chips zurück und versucht es nach 5 Minuten wieder.
- **Rückgabe:** Der Zustand des Anschlusses vor der Übernahme liegt im Speicher und in `/run/ugreen-nas-control-proxmox.control.json`. Er wird beim Ausschalten, beim Modus „BIOS“, bei einem Fehler und beim Beenden des Dienstes zurückgeschrieben und gegengelesen. Bleibt etwas liegen (Absturz), räumt der Dienst beim nächsten Start und `ExecStopPost` der Unit auf; von Hand: `ugreen-nas-proxmox -fan-restore`.

## Einschalten

Standardmäßig **aus**. Auf der Seite im Bereich „Lüfter“ den Haken „Lüftersteuerung dieses Dienstes einschalten“ setzen und bestätigen.
Das Feld erscheint nur, wenn der Dienst mit `-monitor` läuft und das Modell bestätigt ist (bisher nur **DXP2800**, Anschluss 3, belegt durch den Lüfter-Einzeltest).

Modus „BIOS“ lässt die Lüfter bei der Automatik des Chips, auch bei gesetztem Haken.

## Was noch fehlt

Ruhezeiten, mehrere Anschlüsse, getrennte Kurven für CPU- und Gehäuselüfter und eine eigene Temperaturquelle je Gruppe (Original: `internal/fan/inputs*.go`).
Siehe [porting-plan.md](porting-plan.md).
