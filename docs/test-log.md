# Testprotokoll

## DXP2800 mit Proxmox Backup Server 4 (Prototyp 0.1.0)

Gelesen, nichts geschrieben.

| Punkt | Ergebnis |
|---|---|
| DMI-Modell | `DXP2800` erkannt |
| CPU-Temperatur | gelesen (46 °C) |
| Platten | HDD 10,9 T (34 °C) und NVMe (31 °C) mit Temperatur |
| Lüfterchip | kein `fan*_input` im hwmon sichtbar: `it87` ist nicht geladen |
| I2C | 14 Busse `/dev/i2c-0` bis `-13`; `i2c_dev` stand nicht in `/proc/modules` (vermutlich im Kernel eingebaut, seit 0.1.1 wird das erkannt) |
| Kurve | rechnet Standard-Modus bei 46 °C CPU: 34 % (nur Anzeige, `applied: false`) |

Zusatzprüfungen auf demselben Gerät (BIOS `EM_DXP2800_V1.0.26`, Kernel `7.0.14-11-pve`):

| Punkt | Ergebnis |
|---|---|
| hwmon | nur `acpitz`, `nvme`, `coretemp`; `it87.ko` vorhanden, nicht geladen, keine `dmesg`-Zeile |
| I2C-Adapter | `i2c-0` ist `SMBus I801` (`00:1f.4`); `i2c-1` bis `-4` DesignWare, `i2c-5` bis `-13` i915 |
| LED-Controller | `i2cget -y 0 0x3a 0x5a w` gibt `0xc5b2`, die bekannte Kennung |
| I/O-Ports | `/dev/port` und `/dev/mem` vorhanden; `CONFIG_DEVPORT=y`, `CONFIG_STRICT_DEVMEM=y`; `/proc/ioports` ohne Eintrag für `0x2e`/`0x4e` |
| Neustarts | nur saubere Herunterfahr-Einträge, kein Hinweis auf einen Watchdog-Reset |

Offen: Super-I/O-Kennung über `/dev/port` (`-probe-superio`), Verdrahtung der Lüfteranschlüsse.

## Super-I/O auf dem DXP2800 (Prototyp 0.1.2)

`ugreen-nas-proxmox -probe-once -probe-superio`: Chip-ID `0x8613` (IT8613E) an Port `0x2e`. Das LED-Controller-Ergebnis blieb `0xc5b2`.

## Hardware-Monitor des IT8613E auf dem DXP2800 (Prototyp 0.1.3, nur gelesen)

Monitor bei `0x0a30`, Herstellerregister `0x90` (ITE). Werte im Leerlauf:

| Header | U/min | Duty | Modus | Bemerkung |
|---|---|---|---|---|
| 1 | 0 | 50 % | manuell | kein Lüfter, im Unraid-Projekt unbestätigt |
| 2 | 0 | 31 % | automatisch | kein Lüfter |
| 3 | 840 | 23 % | automatisch | der Gehäuselüfter, passt zur Zuordnung im Unraid-Projekt |
| 4 | 0 | 49 % | manuell | kein Lüfter |
| 5 | 27 | – | – | schwebender Eingang, Rauschen; kein PWM-Ausgang bekannt |

Temperatureingänge des Chips: 32, 16 und 38 °C (Zuordnung unbekannt). Nur Header 3 dreht, das passt zu einem Gehäuselüfter an Header 3.
Offen: Schreibtest an Header 3 (mit Wiederherstellung), niedrigste sichere Drehzahl (im Unraid-Projekt 25 % für dieses Modell).

## Prototyp 0.2.0 (Live-Monitor, Schreibtest)

DXP2800 mit Proxmox Backup Server 4, BIOS `EM_DXP2800_V1.0.26`, Kernel `7.0.14-11-pve`.

**Live-Monitor (`-monitor`, nur lesend):** läuft im Dienst; Header 3 meldet 849 bis 897 U/min bei 23 % Duty, automatisch.

**Schreibtest (`ugreen-nas-proxmox -fan-test -yes-write -header 3 -pct 40 -seconds 20`):**

| Zeitpunkt | Drehzahl |
|---|---|
| vorher (automatisch, 23 %) | 849 U/min |
| 1 s nach dem Setzen auf 40 % | 968 U/min |
| ab 3 s, stabil bis 20 s | 997 bis 1001 U/min |
| Ende | `restored: control 0x80, duty 0x3c`, Gegenlesen ohne Abweichung |

Ergebnis: Schreiben und Wiederherstellen funktionieren auf dem DXP2800 unter PBS. Der Lüfter folgt dem Duty (23 % ergibt etwa 850, 40 % etwa 1000 U/min).
Nicht getestet: höhere Leistung, Abbruch durch CPU-Limit, harter Abbruch mit `-fan-restore` auf Hardware.

## Prototyp 0.3.0 (Regler)

Noch nicht auf Hardware gelaufen: Regler (`internal/control`). Die Tests simulieren den Chip und prüfen Übernahme, Untergrenze, Rampe, Notfall, Stillstand,
Fehler beim Schreiben, Rückgabe beim Ausschalten und beim Beenden.

## Prototyp 0.4.0 (LEDs)

Noch nicht auf Hardware gelaufen: LED-Schreiben (`internal/led`). Die Tests prüfen die Frames (Prüfsumme), Bestätigung und Wiederholung, den Wechsel des Frames,
die Status- und Manuell-Looks, den Nachtmodus über Mitternacht und dass bei ausgeschaltetem Schalter nichts geschrieben wird.

## Entwicklungsstand nach 1.0.0 (LEDs)

Gerät: DXP2800, Proxmox Backup Server 4.2.15, Build von `next` (LED-Übersicht, Nachtmodus, Laufwerksstatus mit „Identifizieren“).
Gemeldet vom Maintainer: „mit den LEDs klappt alles“. Er hat die LED-Steuerung eingeschaltet und Farben, Effekte und die Seiten bedient.
Nicht einzeln festgehalten: welche Farben und Effekte genau, ob „Identifizieren“ die richtigen Schächte 1 und 2 blinken ließ, der Nachtmodus und das Ausschalten.
Offen und noch nicht getestet: die Farbe der Netzwerk-LED nach Geschwindigkeit, der Lüfterregler, ein Sensor an der Netzwerkkarte.

## Testkanal und Aktualisierung (DXP2800, Proxmox Backup Server 4.2.15)

Erstes Paket von Hand aus dem Prerelease `next` (`dpkg -i`, Version `1.0.0+next.2`, über ein lokales `1.1.0~dev4`). Die Karte „Aktualisierung und Kanal“ auf „Über“ zeigte
Version, Kanal „Testkanal (next)“, die neueste stabile Version (1.0.0) und den neuesten Testkanal-Build ohne Fehler: GitHub ist vom Server aus erreichbar.

Aktualisierung aus der Oberfläche von `1.0.0+next.2` auf `1.0.0+next.3` (Knopf „Auf 1.0.0+next.3 aktualisieren“): der Dienst läuft danach in der neuen Version, die Seite
ist weiter im PBS eingehängt (Baum, Knopf oben rechts, Karte). Nicht festgehalten: ob die Seite von selbst neu geladen hat und die Meldungen während des Ablaufs.

Beobachtung nach diesem Neustart: „Über“ zeigte für den LED-Controller die Kennung `0x0000` und „keine LED-Steuerung für dieses Gerät“, nach einem Neustart des Dienstes von Hand wieder
`0xc5b2 (passt)` und die LEDs `power`, `netdev`, `disk1`, `disk2`. Die Kennung wird nur beim Start gelesen; die Wiederholung beim Start kommt mit `fix(leds)` (PR 40).

Die Zeilen von „Über“ stimmten mit dem Gerät überein: BIOS `EM_DXP2800_V1.0.26` vom 11.12.2024, Proxmox Backup Server 4.2.15-1 auf Debian 13, Kernel 7.0.14-11-pve, 8 GB DDR5, Lüfterchip IT8613E bei 0x0a30, I2C-Busse
i2c-0 bis i2c-13.

Noch nicht getestet: Wechsel zurück zu stable, Netzwerk-LED nach Geschwindigkeit, Sensoren, Lüfterregler, Nachtmodus mit Badge.

Aktualisierung von `1.0.0+next.6` auf `1.0.0+next.7` mit der Fortschrittsanzeige (vier Schritte, Abschlussmeldung): laut Maintainer funktioniert die Aktualisierung. Nicht einzeln festgehalten:
der Balken beim Herunterladen, das Warten beim Neustart, das Neuladen der Seite und ob die LED-Kennung danach ohne Neustart von Hand wieder `0xc5b2` zeigte (Fix aus PR 40).

Neustart des NAS (DXP2800, PBS 4.2.15-1, Paket 1.1.0): die Seite lud nicht, weil der Dienst nicht aktiviert war (`disabled`). Nach `systemctl enable` startet der Dienst beim Neustart und die Seite ist da.
Seit 1.1.1 aktiviert die Installation den Dienst beim ersten Mal selbst; das ist mit einer Neuinstallation noch nicht geprüft.

Neuladen der PBS-Oberfläche (F5) bei geöffneter Seite, Testkanal-Build nach PR 54: die Seite bleibt offen, und ein Klick auf den Baumeintrag öffnet sie wieder. Vorher verschwand sie
beim Neuladen und kam auch durch Klicken nicht zurück.

Schachtzuordnung (DXP2800, Paket 1.1.1+next.x): „Identifizieren“ lässt jeweils den richtigen Schacht blinken; Schacht n ist der Anschluss ataN. Die Schacht-Karten (Gerät, Port, Seriennummer, Status) nicht einzeln festgehalten.

Meldungen an Proxmox (DXP2800, PBS 4.2.15, Testkanal 1.1.1+next.30): Die erste Testnachricht scheiterte mit `sendmail: getifaddrs: Address family not supported by protocol`, weil die Unit keine Netlink-Sockets erlaubte; mit `AF_NETLINK` nimmt `sendmail` sie an, `proxmox-mail-forward` übergibt sie dem Benachrichtigungssystem. Sie kam bei Gotify an, nachdem im Matcher (`type` = `system-mail`) das Ziel angehakt war. Der Standard-Matcher schickte sie zusätzlich an „mail-to-root“; diese Mail blieb in der Warteschlange hängen (Ionos sperrt die IP). Die echten Ereignisse (Lüfter steht, Notfall-Grenze) sind nicht ausgelöst worden.

