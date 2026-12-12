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

Noch nicht auf Hardware gelaufen: `-monitor` (Live-Anzeige) und `-fan-test` (Schreibtest mit Wiederherstellung). Die Tests simulieren
den Chip, und sie prüfen, dass der Monitor nie beschrieben wird und dass jeder Ausgang des Tests die Register zurückstellt.
