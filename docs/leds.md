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

Dazu: Helligkeit 1 bis 100 % und ein Nachtmodus mit Zeitfenster (über Mitternacht möglich) und eigener Helligkeit; 0 % schaltet die LEDs im Fenster aus.
Es wird nur geschrieben, was sich geändert hat. Ein Fehler wird beim nächsten Takt (3 s) wiederholt.

## Noch nicht auf Hardware belegt

- Das Schreiben der LEDs überhaupt (belegt ist nur das Lesen der Kennung).
- Die **Schachtzuordnung**: Schacht n ist die SATA-Platte am ATA-Port ataN (Schacht 2 ist ata2, ein leerer Schacht 1 verschiebt sie nicht), wie im Unraid-Plugin. Auf dem DXP2800 mit „Identifizieren“ bestätigt: der richtige Schacht blinkt; die Seite Laufwerksstatus zeigt den Port.
- Blinken und Atmen: die Zeiten werden auf die Mindestwerte der UGREEN-Treiber angehoben.

- Das **Signal beim Herunterfahren und Neustart** (Seite „Benachrichtigungen & Herunterfahren“): die Power-LED blinkt oder atmet in einer wählbaren Farbe (Standard orange, aus), wenn das System wirklich herunterfährt oder neu startet (der Dienst fragt `systemctl`, ein bloßer Neustart des Dienstes zählt nicht). Der Nachtmodus gilt weiter; „Testen“ zeigt das Signal 6 Sekunden. Noch nicht auf dem Gerät bestätigt.

Fehlt: Warnungen aus Proxmox (Original: `internal/led/ledctl`, siehe [porting-plan.md](porting-plan.md)).
