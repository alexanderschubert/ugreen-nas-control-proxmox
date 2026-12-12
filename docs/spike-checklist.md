# Spike-Checkliste: erster Test auf einem PVE-9-Node

Ziel: klären, was ohne Zusatzmodule geht. Alles nur lesend, der Reihe nach, jeweils Ergebnis notieren
(Modell, PVE-Version, Kernel, Befehl, Ausgabe).

1. **Modell und Kernel**
   ```bash
   cat /sys/class/dmi/id/product_name; pveversion; uname -r
   ```
2. **Prototyp starten**
   ```bash
   apt install ./ugreen-nas-control-pbs_<version>_amd64.deb  # or -pve_
   systemctl start ugreen-nas-control-proxmox
   curl -s http://127.0.0.1:8444/api/status
   ```
   Erwartet: Modell, CPU-Temperatur, Platten. Fehlt etwas, steht es als leer oder `null` da, nicht als Absturz.
3. **Lüfterchip sichtbar?**
   ```bash
   ls /sys/class/hwmon/*/name | xargs -n1 cat
   sensors 2>/dev/null | head -30
   ```
   Wird `it8613` oder `it87` nicht gelistet: der Treiber fehlt im Standardkernel. Das ist die Kernfrage für den Lüfter-Teil.
4. **I2C für die LEDs**
   ```bash
   lsmod | grep i2c_dev || modprobe i2c-dev
   ls /dev/i2c-*
   ```
5. **Konflikte ausschließen**
   ```bash
   lsmod | grep -E 'led_ugreen|leds_sio_201x|ug_201x'; systemctl list-units | grep -i -E 'ugreen|fancontrol'
   ```
   Läuft ein anderes LED- oder Lüfter-Tool, zuerst stoppen. Zwei Schreiber an einem Chip lassen die Werte springen.
6. **BIOS-Watchdog notieren**: ob im BIOS aktiv. Er darf nicht deaktiviert werden, solange der Dienst später nicht füttert.
7. **Ergebnis** als Issue in diesem Repository festhalten: Modell, Kernel, Ausgaben aus 1 bis 5.

8. **Hardware-Probe des Dienstes** (nur lesend, Dienst vorher stoppen oder in einem zweiten Aufruf laufen lassen):
   ```bash
   ugreen-nas-proxmox -probe-once
   ugreen-nas-proxmox -probe-once -probe-superio
   ```
   Die erste Zeile liest die Kennung des LED-Controllers bei `0x3a` am SMBus I801 (erwartet `0xc5b2`). Die zweite liest zusätzlich die
   Kennung des Super-I/O-Chips über `/dev/port` (IT8613E: `0x8613`). Dafür schreibt der Dienst den üblichen Schlüssel und den Index
   an Port `0x2e`, liest die zwei ID-Register und verlässt den Konfigurationsmodus wieder; es wird keine Einstellung verändert.
   Nur mit `-probe-superio`, nie automatisch.

Erst wenn 3 und 4 klar sind, lohnt sich der Schreibzugriff.
