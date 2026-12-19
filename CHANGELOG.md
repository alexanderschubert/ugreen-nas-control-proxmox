## 1.3.0 - 2026-12-19

### Features
- Case: the DXP480T Plus, which has no bays, gets a front view of its own (the door over the M.2 slots and the power button) on the overview, the LED page and the dashboard tile.
- Case: the rear and inside drawings of the Unraid plugin are there for every model it knows (DH, DX, DXP, iDX), not only for the DXP2800; only the DXP2800 has been compared with a real device.
- Demo: the demo mode (`-demo`) and the demo page on the site know every model of the Unraid plugin; a list in the sidebar switches the model and the product (PBS or PVE), and the case page draws that model.
- Diagnostics: `ugreen-nas-proxmox -diag` prints one anonymised, read-only block with the model, BIOS, kernel, loaded modules and chip readings for a bug report.
- Fans: a deadband keeps the fan from following small changes of the curve, and quiet hours cap the fan speed in a window of the day (days selectable, over midnight possible); the emergency limits always override both, and both are off by default.
- Fans: on the Safety page, drives can be left out of the fan control: a ticked drive counts neither for the case fans nor for the emergency limit (for example an external SSD that runs warm by itself). None is left out by default.
- Fans: the Safety page has an NVMe offset (0 to 30 °C, default 15 °C, as in the Unraid plugin): an NVMe SSD counts that much cooler for the case fans and the disk limit, because SSDs run warmer than hard disks. Until now an SSD counted with its full temperature.
- Fans: the fan settings (mode, curve, lowest speed, limits, deadband, quiet hours) can be exported to a file and imported again with a preview of what changes; a profile never switches the fan control on.
- Front panel: the page "Frontblende" shows whether the power and reset button are held, for the models whose button registers UGREEN's driver lists. The service only reads them.
- LEDs: in status mode the bay LEDs show a ZFS scrub (cyan, breathing), a resilver (orange, breathing), a faulted pool member or a failing SMART test (red, blinking) and SMART warnings (amber, breathing), and the power LED breathes while a backup, sync or verify job runs and blinks red when the last run of a job failed; each state can be switched off, and the demo has a state list to try them.
- MQTT: the service can send the state of the NAS (model, temperatures, fans, bays with SMART and ZFS, SSDs, network, jobs and alarms) to an MQTT broker for Home Assistant or a display; it is off by default, set up on the Settings page with a connection test, and only reads.
- Power on after AC loss: the Settings page shows what the IT8613E does when mains power returns (start, stay off, last state) and, on the DXP2800, can set it. Setting is off by default, and the service writes the choice again after the BIOS reset it.
- Safety page: the card "Lüfter steht" has a switch to be notified through Proxmox when a fan stands still (0 rpm for 16 seconds), like the Unraid plugin; it is the same setting as on the Settings page and saves at once.
- Sensors: the page lists the processor and board temperatures (CPU with its limit, hottest core, graphics, ACPI zone, the inputs of the fan chip) and the fans (name, speed, power, who drives it) like the Unraid plugin, and shows only what is found; the fan chip table is gone.
- Watchdog: the Overview shows whether the BIOS has armed the IT8613E watchdog, which resets the box when nothing feeds it. The service only reads it.

### Fixes
- Dashboard tile: the cases of eight bays are drawn as high as those of six bays, so they come out wider instead of flatter.
- Dashboard tile: a case with four or more bays gets a row of its own and is drawn wider, with the fan and the temperatures below it, instead of being squeezed into a narrow column.

### Docs
- The README links to the live demo of the page on GitHub Pages.

## 1.2.2 - 2026-12-13

### Fixes
- About page: "Fragen und Austausch" links to the discussions of this repository instead of the ones of the Unraid plugin.

## 1.2.1 - 2026-12-13

### Fixes
- Test channel: the rolling prerelease is now called `next-channel`, because GitHub keeps the tag `next` reserved after an immutable release; versions before this one do not see the test channel any more and need a manual update.
- The tag on the logo (PBS, PVE or Proxmox) is black with an orange ring, the colours of Proxmox, like the icon in the README.

### Docs
- The README and the notes of each release show the icon with the tag PBS or PVE.

### Maintenance
- The repository moved to ugreen-nas-control/ugreen-nas-control-proxmox: the updater and all links use the new address, and installed versions (1.2.0) that still ask the old address are redirected by GitHub.
- Updates: a service that still has the old repository address in `-repo` now asks the new address directly instead of relying on the GitHub redirect.

## 1.2.0 - 2026-12-13

### Features
- Drive status: the bay cards show the serial number, the state OK (or warm, too hot, empty) and below it Standby or the temperature, like the plugin.
- Drive status: one card per bay in a grid, with the LED of the bay, port, drive, state and the Identify button.
- History: the fan history looks and works like the one of the Unraid plugin, with a lane of what drives the fan (the CPU, the hottest disk by name, or the BIOS when the service does not regulate), crosshair and tooltip, legend, a finer 24 hour view and a table.
- History: the lane names the kind of the hottest drive (HDD, SSD or NVMe), each with its own colour and legend entry; the device name stays in the tooltip.
- Settings: the service can report to Proxmox when a fan stands still or an emergency limit is reached (a mail to root that Proxmox turns into a system-mail notification), with a test button.
- Settings: a new page with the fan control switch, the colour scheme (system, dark, light) and the temperature unit (°C, °F or both); the page, the history and the dashboard tile follow the unit.
- LEDs: the power LED can signal a shutdown or reboot by blinking or breathing in a colour of your choice, with a test button, like the Unraid plugin.

### Fixes
- Drive status: on the DXP2800 the bay order is confirmed with Identify, so the page no longer asks to check it.
- Proxmox Backup Server: the page stays open after a reload and opens again from the menu entry.
- History: the CPU temperature curve is visible again; the line of the input that drives the fan no longer hides it.
- The menu entry "Rückmeldung" is now called "Feedback".
- The start-up self test of the login no longer writes "login check refused a ticket" to the journal; its made-up ticket is refused on purpose.
- Messages to Proxmox: the test message no longer fails with "getifaddrs: Address family not supported"; the service may now use netlink sockets, which Postfix needs.

## 1.1.1 - 2026-12-12

### Fixes
- Boot: a first installation enables the service for the next boot (it stayed off, so the page was gone after a reboot), it starts after the Proxmox services, waits up to two minutes for the Proxmox API and systemd keeps trying every 5 seconds.
- Updates: the SHA-256 sum is also read from the SHA256SUMS-<product> file of a stable release when GitHub gives no digest for the asset.

## 1.1.0 - 2026-12-12

### Features
- About: the page follows the plugin (your device with the status per function, system details with BIOS, kernel, uptime and the Proxmox version, and a project card with links, channel, credits).
- Updates: the About page shows the installed version and channel and switches between the stable releases and the test channel "next" (and back), with a check against the SHA-256 sum; only the logged-in root@pam can do it, `-update off` switches it off.
- LEDs: a Drive status page with the disk in each bay, its temperature and LED look, and an Identify button that makes the LED of a bay blink white for 30 seconds.
- Fans: a History page shows the last hour or 24 hours of fan speed, rpm and temperatures and which input drove the curve; the service keeps the samples in memory only.
- Fans: the fan page follows the plugin (fan tiles, mode tiles, curve chart with draggable points, point table, lowest speed, a save bar) and a Safety page holds the emergency limits for CPU and disks with the headroom.
- Feedback: a page to say what works on your device (LEDs, fans, case view, sensors), collect a scrubbed summary of the check and open a pre-filled GitHub issue; nothing is sent until you submit it there.
- LEDs: the LED page follows the plugin's LED overview (mode, colour fields with hex input, effect tiles, individual bays, preview with the case) with a separate night mode page; in status mode the chosen colours count for the normal states.
- LEDs: on a wide window the LED overview puts the preview beside the settings, as in the plugin.
- LEDs: the network LED can take a colour for the negotiated link speed (10 Mbit/s to 10 Gbit/s), so a cable that only negotiated a lower speed shows; the page lists the current link speed.
- Night mode: while it is active a badge "Nachtmodus bis 07:00" shows beside the page title and the LED pill on the overview says so; the state also ends when the LED control is switched off.
- Overview and case: the SSDs with their temperature and a warning sign under the case, a link to the drive details and the LED state, links to the inside and the rear from the cards, and buttons from the case page to the bay LEDs and the fan settings.
- Overview: a card "Processor and memory" with the CPU name and threads, the RAM size and type and the modules, as in the plugin; the network card shows the temperature of the network card's chip where the driver has a sensor.
- Sensors: the page follows the plugin (chips for the fan controller, the LED controller and the model; cards for processor and mainboard, NVMe SSDs with all their sensors, drives, network cards with PHY and MAC temperature and memory modules) and reads the board, graphics and SSD sensors.
- Web page: light or dark follows the system setting and changes with it; the button cycles Auto, Light and Dark, and the dashboard tile follows the same choice.
- Updates: the update shows its four steps (download with a percentage, check, install, restart), says when the service restarts and shows "Aktualisierung abgeschlossen" with the new version once it runs.
- Dashboard tile: while the night mode is active the header shows "Nachtmodus bis 07:00" and a link pill leads to the night mode page.

### Fixes
- Bays: a bay is the disk on the ATA port of the same number, as in the plugin, so a disk alone in bay 2 no longer counts as bay 1 (wrong drive card, LED and Identify on the wrong bay); the drive status page shows the ATA port.
- Updates: "Back to stable" is not the highlighted button and says so when the stable release is older than the installed test build, so nobody goes back to a version without the newer pages by accident.
- LEDs: the service asks the LED controller again for up to 16 seconds when its identity does not come back right after a start (0x0000), so the LED control is not left off until the next restart.
- Updates: the page no longer reports a failed update when the target version is unknown or the running version is newer than the target, and a real failure names the expected and the installed version.

## 1.0.0 - 2026-12-12

### Features
- Fans: a controller applies the fan curve on the DXP2800 (header 3) with emergency limits, a floor of 25 percent and hand-back to the chip's automatic mode on every exit; off by default.
- Fans: the command `-fan-test` sets one header to a speed for a few seconds and writes the original registers back, `-fan-restore` undoes an interrupted run.
- LEDs: status mode, manual colours and effects and a night mode for the front LEDs of the DXP2800; off by default.
- Web interface: a tile "UGREEN NAS Control" on the dashboard of the Proxmox Backup Server, as wide as the other tiles and in their grey, with the case front and its LEDs on the left and the fan, the temperatures and links into the page beside it.
- Web interface: the page appears as "UGREEN NAS Control" inside the Proxmox Backup Server web interface, served over HTTPS behind the Proxmox login; `-gui-install` and `-gui-remove`.
- Web page: the design of the Unraid plugin (side bar, cards, mode tiles, switches, light and dark) and the drawings of the case, front with live LED colours, rear and inside, for the DXP2800.
- Web page: the plugin's logo with a small badge on its corner that says which Proxmox product runs (PBS, PVE, or Proxmox for both), also in the page icon.
- Packages: one .deb per product, `ugreen-nas-control-pbs` for the Proxmox Backup Server and `ugreen-nas-control-pve` for Proxmox VE (page on port 8444 behind the Proxmox login); releases carry both.
- Status page for UGREEN NAS on Proxmox VE and Backup Server: model, CPU and disk temperatures, IT8613E fan monitor, LED controller identity, light and dark.

