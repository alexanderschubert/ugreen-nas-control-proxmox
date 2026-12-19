# Web page

The page uses the design of the [Unraid plugin](https://github.com/ugreen-nas-control/ugreen-nas-control) (MIT): the same stylesheet, the same markup
components (cards, switches, buttons, mode tiles, pills, range fields) and the same drawings of the case: front with bays and LEDs, rear and inside.
Light and dark follow the system and change with it; the button at the bottom of the side bar cycles Auto, Light and Dark and remembers a fixed choice. The dashboard tile uses the same setting.

| Page | What it shows |
|---|---|
| Übersicht | the case with live LED colours, cooling, temperatures, network |
| Gehäuse | drives, rear and inside drawings |
| Sensoren | processor and board temperatures (CPU with its limit, hottest core, iGPU, ACPI zone, the chip inputs), the fans, SSDs, disks, network, memory; only what is found is listed |
| Lüfter | the controller switch, mode tiles, curve, limits |
| LEDs | the LED switch, status or manual mode, colours and effects, night mode |
| Über | what the service detected |

## Widget

`widget.html` is the compact tile for the dashboard of the Backup Server ([gui.md](gui.md#dashboard-widget)); it uses the same vendored files.

## Vendored files

`web/vendor/plugin.css` and `web/vendor/plugin-ui.js` come from the Unraid plugin and are generated, not edited:

```bash
scripts/vendor-plugin-ui.sh /path/to/ugreen-nas-control
```

The script needs bun. It copies the stylesheet and bundles the plugin's markup functions and the case drawings (taken out of its `app.ts` by
`scripts/vendor/assemble.ts`) into one script that sets `window.UncUI`. The first line of both files names the commit they were taken from.
Run it again to take a newer design.

## Data for the drawings

`/api/status` carries `hardware`: bays (drive, temperature, standby), network ports, SSDs and memory slots (SMBIOS type 17 from
`/sys/firmware/dmi/entries`, needs root). A bay is the disk on the ATA port of the same number (bay 2 is ata2, an empty bay 1 does not move it up) and the SSDs the order of their device names; both are
assumptions until a device test confirms them. The rear and inside drawings are the plugin's, one set per model (`scripts/vendor-plugin-ui.sh` takes them from the plugin). Every drawing
reads the same `hardware` data; only the DXP2800 has been compared with a real device. A model the plugin does not draw shows a note instead.
The plugin has no front for a box without bays, so `web/case-extra.js` draws the one of the DXP480T Plus (after a photo of the front: a door over the M.2 slots with the model name, and the power button whose ring is the power LED); the overview, the LED page and the dashboard tile use it, with the power LED painted like the others.

## Not done

The Unraid plugin's other pages (history, safety limits, MQTT, front panel, languages) and its i18n; this page is German only.
