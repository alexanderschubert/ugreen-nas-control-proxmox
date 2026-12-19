# LEDs

Der Dienst schreibt die Front-LEDs des **DXP2800** über den LED-Controller (I2C-Adresse `0x3a` am SMBus I801). Frame, Befehle und
Bestätigung folgen dem LED-Tool des Unraid-Plugins (MIT) und miskcoo/ugreen_leds_controller:

- ein Registerblock pro LED, Prüfsumme big-endian, der Controller bestätigt mit einer 1 in Register `0x80`; bis zu fünf Versuche je Frame;
- zwei Frames: der DX/DXP-Frame (mit der ID im Block) und der SMBus-Block-Frame (ohne ID). Die Reihenfolge folgt der DMI-Systemversion
  (`EM_` darin: DX/DXP zuerst); der Frame, der zuletzt bestätigt wurde, geht danach zuerst;
- LEDs des DXP2800: `power`, `netdev`, `disk1`, `disk2`.

## Einschalten

Standardmäßig **aus**. Auf der Seite im Bereich „LEDs“ den Haken „Front-LEDs mit diesem Dienst steuern“ setzen und bestätigen.
Beim Ausschalten wird nichts geschrieben, die LEDs behalten ihren letzten Zustand (wie im Unraid-Plugin).
Das Feld erscheint nur, wenn der Controller beim Start die Kennung `0xc5b2` meldet und das Modell bekannt ist.

## Modi

| Modus | Verhalten |
|---|---|
| Status | Power weiß. Netzwerk blau mit Link, rot ohne; ohne physischen Port schwach weiß. Schächte: grün, gelb ab 45 °C, rot ab der Platten-Grenze, gedimmt im Standby, aus ohne Platte. |
| Manuell | Pro LED Farbe und Effekt (statisch, atmen, blinken, aus). |

## Zustände von Proxmox

Im Statusmodus zeigen die LEDs mehr als die Temperatur. Jeder Zustand lässt sich einzeln abschalten (Seite „LED-Übersicht“, Karte „Zustände von Proxmox“, Standard: an). Er gilt nur, solange die LEDs überhaupt vom Dienst gesteuert werden.

| LED | Anzeige | Quelle |
|---|---|---|
| Schacht | rot blinkend: die Platte meldet einen SMART-Fehler, oder sie ist in ihrem ZFS-Pool `FAULTED`, `UNAVAIL`, `OFFLINE`, `REMOVED` oder `DEGRADED` | `smartctl -H` (Gesundheitstest, bei NVMe die kritische Warnung), `zpool status -L -P` |
| Schacht | rot: Platten-Grenze erreicht (wie bisher) | Temperatur |
| Schacht | gelb atmend: SMART-Warnung, also neu zugewiesene (5), ausstehende (197) oder nicht korrigierbare (198) Sektoren | `smartctl -A` |
| Schacht | orange atmend: ein Resilver läuft (nur die Platte mit `(resilvering)`, sonst alle Mitglieder des Pools) | `zpool status` |
| Schacht | türkis atmend: ein Scrub läuft im Pool der Platte | `zpool status` |
| Schacht | gelb: ab 45 °C; gedimmt im Standby; aus ohne Platte (wie bisher) | Temperatur |
| Power | atmet in der eingestellten Farbe, solange ein Auftrag läuft | `proxmox-backup-manager task list` (Backup Server: Backup, Sync, Prüfung, Bereinigung, Garbage Collection), `pvesh get /nodes/<Name>/tasks` (VE: Backup, vzdump) |
| Power | rot blinkend: der letzte Lauf eines Auftrags (nach Art und Name) endete mit einem Fehler, bis zu 48 Stunden oder bis ein Lauf gelingt; „WARNINGS“ zählt nicht als Fehler | dieselbe Aufgabenliste |

Reihenfolge je Schacht: Fehler vor Hitze vor SMART-Warnung vor Resilver vor Scrub vor gelb und Standby. Das Signal beim Herunterfahren geht vor einem fehlgeschlagenen Auftrag.
Die Pools und Aufgaben werden alle 30 Sekunden im Hintergrund gelesen, SMART alle 15 Sekunden mit den Temperaturen (`-n standby` weckt keine schlafende Platte, dort bleibt SMART leer). Eine Maschine ohne ZFS oder eine Aufgabenliste, die sich nicht lesen lässt, zeigt nichts an. Es wird nur gelesen.
NVMe-Platten haben keinen Schacht und zählen nicht zu den Pool-Zuständen.

In der Demo wählt „Zustand“ in der Seitenleiste ein Szenario und zeigt, was die LEDs dann tun.

Dazu: Helligkeit 1 bis 100 % und ein Nachtmodus mit Zeitfenster (über Mitternacht möglich) und eigener Helligkeit; 0 % schaltet die LEDs im Fenster aus.
Es wird nur geschrieben, was sich geändert hat. Ein Fehler wird beim nächsten Takt (3 s) wiederholt.

## Noch nicht auf Hardware belegt

- Das Schreiben der LEDs überhaupt (belegt ist nur das Lesen der Kennung).
- Die **Schachtzuordnung**: Schacht n ist die SATA-Platte am ATA-Port ataN (Schacht 2 ist ata2, ein leerer Schacht 1 verschiebt sie nicht), wie im Unraid-Plugin. Auf dem DXP2800 mit „Identifizieren“ bestätigt: der richtige Schacht blinkt; die Seite Laufwerksstatus zeigt den Port.
- Die **Zustände von Proxmox**: Wie `zpool status`, `smartctl` und die Aufgabenlisten auf einem echten Backup Server und einem VE-Knoten aussehen, ist nach Beispielen und den Handbüchern geparst, auf einem Gerät nicht gesehen. Besonders offen: die Spalten der Ausgabe von `proxmox-backup-manager task list --output-format json` und der Zuordnung von ZFS-Mitgliedern zu Schächten (Geräte `sdX` ohne Partition).
- Blinken und Atmen: die Zeiten werden auf die Mindestwerte der UGREEN-Treiber angehoben.

- Das **Signal beim Herunterfahren und Neustart** (Seite „Benachrichtigungen & Herunterfahren“): die Power-LED blinkt oder atmet in einer wählbaren Farbe (Standard orange, aus), wenn das System wirklich herunterfährt oder neu startet (der Dienst fragt `systemctl`, ein bloßer Neustart des Dienstes zählt nicht). Der Nachtmodus gilt weiter; „Testen“ zeigt das Signal 6 Sekunden. Noch nicht auf dem Gerät bestätigt.

Fehlt: Effekte Regenbogen und Temperatur, Helligkeit je LED und Netzwerk-LED nach Verkehr (Original: `internal/led/ledctl`, siehe [porting-plan.md](porting-plan.md)).
