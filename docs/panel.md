# Front panel

## What the service does

It reads the power and reset button, nothing else. The page "Frontblende" (System, only for a model with button registers) and `/api/status` (`panel`) show for each button held, released or unreadable, and the pad words as read (`raw`). The service does not react to a press (no shutdown) and does not drive the beeper.

The read maps one page of `/dev/mem` read only per pad register, at most every 2 seconds, and unmaps it again. A button is bit 1 of a 32-bit pad register (bit 16 on the GT models). Power is active high and reset active low, except on the DXP2800 GT, where power is active low and there is no reset button.

| DMI product_name | Power register | Reset register |
| --- | --- | --- |
| `DXP2800`, `DXP2800S`, `DXP4800`, `DXP4800S` (exact) | 0xFD6A0980 | 0xFD6D0B50 |
| `DXP4800 Plus*`, `DXP4800 Pro*` | 0xFD6A0980 | 0xFD6D0A10 |
| `DXP6800*`, `DXP8800*`, `FORT 6*` | 0xFD6A0B40 | 0xFD6D0A10 |
| `DXP480T Plus*` | 0xFD6E0810 | 0xFD6E0770 |
| `iDX6011*`, `iDX6012*` | 0xE0D20860 | 0xE0D508A0 |
| `DH2600*` | 0xFD6D0B20 | 0xFD6E0800 |
| `DX4600*`, `DX4700*` | 0xFD6D0690 | 0xFD6D0890 |
| `DXP4800 GT` (exact) | 0xFED81524, bit 16 | 0xFED81520, bit 16 |
| `DXP2800 GT` (exact) | 0xFED81510, bit 16, active low | none |

`*` is a prefix match, as in the vendor driver. `DXP6800 Ultra` and `DXP8800 Ultra` are newer than the vendor source and are not read.

A pad that reads `0xFFFFFFFF` is unreadable, not released: real pad registers have reserved bits that read 0, and all ones is what a bus read nobody answers returns. A kernel with `STRICT_DEVMEM` may refuse the read; the card then shows the error.

## Power button as ACPI button

On some models the power button is a plain ACPI button (`PNP0C0C`), which the pad register does not follow. For these the page and `/api/status` (`power_acpi`) say so and the power register is not read; the reset button is still read.

- DXP2800: seen on a box with BIOS `EM_DXP2800_V1.0.26` and a Proxmox kernel 7.0: the pad word `0xFD6A0980` read `0x44000100` before and during a press (the system's handling of the key was held back with `systemd-inhibit`), and `/proc/bus/input/devices` lists `Power Button` on `PNP0C0C/button/input0`.
- DXP4800 Plus and DXP8800 Plus: reported by the Unraid plugin (its issues 266 and 165).

The power button itself works as usual: a press makes the system shut down, or the firmware power off on a long hold. This service does not react to it. The reset button was not pressed in the test, so its register stays unconfirmed.

## Not done

Reacting to the power button (shutdown on a held button), the beeper, and the press events of the vendor driver. On the DXP4800 Plus and DXP8800 Plus the power button is a plain ACPI button, which these registers may not show. The iDX6011/6012 power key may sit on ACPI too.

Not confirmed with this service: the reading on any real device. The addresses are vendor facts (`ug_gpio_btn.c:248-471` at `c75c5ab`, GPL-2.0-only; no code copied).
