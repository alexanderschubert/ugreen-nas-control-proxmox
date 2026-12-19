# Lüfterregler

Der Dienst regelt einen Lüfteranschluss des IT8613E nach der Kurve der Seite. Er folgt dem Daemon des Unraid-Plugins (MIT):

- **Takt:** alle 2 Sekunden.
- **Eingang:** die heißere von CPU und heißester Platte (Platten werden im Hintergrund alle 15 Sekunden gelesen, `smartctl -n standby` weckt keine schlafende Platte).
- **Hoch sofort, runter langsam:** Mehr Leistung gilt sofort, weniger höchstens 2 % pro Takt, damit der Lüfter nicht pendelt.
- **Untergrenze:** nie unter 25 % (Modellgrenze des DXP2800 im Unraid-Projekt) und nie unter „Niedrigste Drehzahl“ der Seite.
- **Notfall:** CPU nicht lesbar, CPU- oder Platten-Grenze erreicht ergibt 100 %.
- **NVMe-Abzug:** Seite „Sicherheit“, Karte „NVMe-Abzug“ (`nvme_offset`, 0 bis 30 °C, Standard 15 wie im Unraid-Plugin). Die Temperatur einer NVMe-SSD zählt um diesen Betrag kühler, für die Gehäusekurve und für die Platten-Grenze, weil SSDs wärmer laufen als Festplatten. Festplatten werden nie abgezogen. Die Karte zeigt die Rechnung („nvme 44 °C − 15 °C = 29 °C“) und ob die SSD die Gehäuselüfter steuert. Gehört nicht zum Profil.
- **Laufwerke ausschließen:** Seite „Sicherheit“, Karte „Laufwerke ausschließen“ (`exclude_disks` in der Konfiguration, Schlüssel ist die Seriennummer, sonst der Gerätename). Ein ausgeschlossenes Laufwerk zählt weder für die Kurve noch für die Platten-Grenze; angezeigt wird seine Temperatur weiter, und die LED- und MQTT-Anzeigen sind nicht betroffen. Gehört nicht zum Profil. Standard: keines. Werden alle Laufwerke ausgeschlossen, gilt die Platten-Temperatur als nicht vorhanden (nur die CPU zählt).
- **Stillstand:** Meldet der Lüfter bei mindestens 20 % acht Takte lang 0 U/min, gibt der Regler ihn an die Automatik des Chips zurück und versucht es nach 5 Minuten wieder.
- **Rückgabe:** Der Zustand des Anschlusses vor der Übernahme liegt im Speicher und in `/run/ugreen-nas-control-proxmox.control.json`. Er wird beim Ausschalten, beim Modus „BIOS“, bei einem Fehler und beim Beenden des Dienstes zurückgeschrieben und gegengelesen. Bleibt etwas liegen (Absturz), räumt der Dienst beim nächsten Start und `ExecStopPost` der Unit auf; von Hand: `ugreen-nas-proxmox -fan-restore`.

## Totband und Ruhezeit

Beides ist standardmäßig aus und kommt aus dem Unraid-Plugin (MIT, `schedule.go`, `shape.go`). Die Reihenfolge je Takt: Kurve, Untergrenze, **Totband**, **Ruhezeit**, Glättung nach unten, Notfall. Ein Notfall (CPU nicht lesbar, CPU- oder Platten-Grenze erreicht) geht an beiden vorbei und läuft mit 100 %.

- **Totband** (Seite „Lüfter“, 0 bis 10 %): Ein neuer Zielwert gilt erst, wenn er sich vom zuletzt übernommenen um mindestens so viele Prozent unterscheidet. 100 % hält das Totband nie zurück. Der Zustand beginnt neu, wenn der Dienst den Lüfter übernimmt oder zurückgibt.
- **Ruhezeit** (derselbe Bereich): ein Zeitfenster am Tag (Beginn und Ende als `HH:MM`, über Mitternacht möglich, Wochentage wählbar), in dem der Lüfter höchstens mit einer eingestellten Drehzahl läuft (20 bis 90 %). Die Zeit ist die Ortszeit des Rechners; ein Fenster über Mitternacht gehört dem Tag, an dem es beginnt (23:00 bis 07:00 nur freitags: Samstag 03:00 ist ruhig, Freitag 03:00 nicht). Die Grenze liegt nie unter der Untergrenze des Dienstes (25 %) und nie unter „Niedrigste Drehzahl“. Das Fenster gilt auch, solange der Lüfter noch herunterläuft: erst die Grenze, dann der Ablauf von höchstens 2 % je Takt. Die Seite zeigt „Ruhezeit läuft: höchstens N %“, die Status-API `control.quiet` und `control.quiet_pct`.

## Profile

Seite „Lüfter“, Bereich „Profil“: „Einstellungen exportieren“ legt eine JSON-Datei an (`ugreen-nas-fan-profil.json`, mit den ungespeicherten Änderungen der Seite, wenn es welche gibt), „Profil importieren …“ liest eine ein. Der Import zeigt erst, was sich ändert (Modus, Kurve, niedrigste Drehzahl, Notfall-Grenzen, Totband, Ruhezeit); „Übernehmen“ trägt die Werte in die Seite ein, gültig werden sie erst mit „Speichern“.
Die Datei enthält `schema` (1), `kind` (`ugreen-nas-control-proxmox-fan-profile`), `mode`, `min_pct`, `points`, `limits`, `deadband` und `quiet`. **Sie enthält nie den Schalter der Lüftersteuerung:** Ein Profil, auch ein fremdes, kann den Dienst nicht anfangen lassen, am Lüfter zu schreiben. Der Dienst prüft die Datei vor der Vorschau wie ein Speichern (`POST /api/fan-profile/check`, schreibt nichts): ein anderes `kind` oder Schema, unbekannte Schlüssel, eine Datei über 32 KiB oder Werte außerhalb des erlaubten Bereichs werden mit Grund abgelehnt.
Die Profile anderer Lüfter-Programme von Unraid (Dynamix Auto Fan, FanCtrlPlus) liest der Dienst nicht, die gibt es unter Proxmox nicht.

## Einschalten

Standardmäßig **aus**. Auf der Seite im Bereich „Lüfter“ den Haken „Lüftersteuerung dieses Dienstes einschalten“ setzen und bestätigen.
Das Feld erscheint nur, wenn der Dienst mit `-monitor` läuft und das Modell bestätigt ist (bisher nur **DXP2800**, Anschluss 3, belegt durch den Lüfter-Einzeltest).

Modus „BIOS“ lässt die Lüfter bei der Automatik des Chips, auch bei gesetztem Haken.

## Was noch fehlt

Mehrere Anschlüsse, getrennte Kurven für CPU- und Gehäuselüfter und eine eigene Temperaturquelle je Gruppe (Original: `internal/fan/inputs*.go`).
Siehe [porting-plan.md](porting-plan.md).
