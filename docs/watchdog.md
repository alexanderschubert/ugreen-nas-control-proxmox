# Watchdog

The IT8613E has a hardware watchdog (logical device 7 of the Super-I/O). If the BIOS arms it and nothing feeds it, the box resets after the timeout.

## What the service does

The service only reads. It never writes a watchdog register and does not feed the timer. A non-zero write to the value registers would also start a stopped timer, so feeding needs its own step, tested on a device first.

The page (Hardware, card "Watchdog") and `/api/status` (`watchdog`, only with `-monitor`) show:

| State | Meaning |
| --- | --- |
| `armed` | value non-zero, `0x71` bit 0 clear, `0x72` bit 5 (`TOVE`) clear: the BIOS timer runs |
| `off` | value 0 |
| `not_counting` | non-zero value that fails the armed rule, the stale value of a timer the BIOS switched off |
| `yielded` | the kernel module `it87_wdt` is loaded and owns the chip; nothing is read |
| `unavailable` | the chip could not be read |

`raw` carries `0x71`-`0x74` as read, `unit` is `seconds` or `minutes` (`0x72` bit 7). The armed rule rests on two readings of a DXP6800 Pro: BIOS watchdog on `0x71=00 0x72=80 0x73=b4`, off `0x71=01 0x72=20 0x73=38`.

A box that resets by itself while the state is `armed`: switch the watchdog off in the BIOS.

Models with this chip: DXP2800, DXP4800, DXP4800 Plus/Pro, DXP6800 Pro, DXP8800 Plus. The IT5571 EC watchdog of the DXP4800 GT and iDX6011 Pro is not read yet.
