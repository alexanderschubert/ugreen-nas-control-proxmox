# Power on after AC loss

What the box does when mains power returns after an outage: start, stay off, or return to the state before the loss.

## What the service does

It only reads. The Sensors page (card "Einschalten nach Stromausfall") and `/api/status` (`power_on`, only with `-monitor`) show `mode` (`on`, `off`, `last`, `unknown`) and the two registers as read (`raw`). Nothing is written; setting the mode, and restoring it after the BIOS reset it, is a later step.

IT8613E models (DXP2800, DXP4800, DXP4800 Plus/Pro, DXP6800 Pro, DXP8800 Plus): logical device 4, registers `F2` and `F4`, value `(F2[5] << 2) | F4[6:5]`: 1 = on, 3 = off, 7 = last. Any other value is `unknown`, because an older BIOS encodes the bits differently.

The BIOS has its own option (Power Loss). With it on Power On the box starts either way, so the register only decides while the BIOS says Power Off. Other chips (EC of the DXP4800 GT and iDX6011 Pro, the DXP2800 GT) are not read yet.

Not confirmed with this service: the reading on any real device. The decoding table comes from the Unraid plugin, which confirmed it on a DXP6800 Pro.
