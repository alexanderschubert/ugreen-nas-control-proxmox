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

Offen: welcher I2C-Bus den LED-Controller trägt (`i2cdetect -l`), ob `it87` mit IT8613E auf dem PBS-Kernel verfügbar ist.
