# Power on after AC loss

What the box does when mains power returns after an outage: start, stay off, or return to the state before the loss.

## What the service does

The Settings page (card "Einschalten nach Stromausfall") and `/api/status` (`power_on`, only with `-monitor`) show `mode` (`on`, `off`, `last`, `unknown`), the two registers as read (`raw`), `settable` and the last error.

Setting it is off by default (`power_on` in the config is empty: the board is left alone). With `on`, `off` or `last` the service compares the board with the wish at start and every 10 seconds, and writes only when they differ, because the BIOS sets the board back to stay off at every start. A write changes only `F2[5]`, `F4[5]` and `F4[6]` (F2 first, only the registers that change), then reads the mode back; a value that did not take is an error. A mode that reads as `unknown` is never written (this BIOS may encode the bits differently). Only the DXP2800 is released for writing, like the fan control. Stopping the service leaves the board as set: the mode is the choice the user made, not a temporary override; to stop writing choose "nicht ändern".

IT8613E models (DXP2800, DXP4800, DXP4800 Plus/Pro, DXP6800 Pro, DXP8800 Plus): logical device 4, registers `F2` and `F4`, value `(F2[5] << 2) | F4[6:5]`: 1 = on, 3 = off, 7 = last. Any other value is `unknown`, because an older BIOS encodes the bits differently.

The BIOS has its own option (Power Loss). With it on Power On the box starts either way, so the register only decides while the BIOS says Power Off. Other chips (EC of the DXP4800 GT and iDX6011 Pro, the DXP2800 GT) are not read or set yet.

Not confirmed with this service: the reading and the write on any real device, and that the BIOS menu agrees. The decoding table comes from the Unraid plugin, which confirmed it on a DXP6800 Pro.
