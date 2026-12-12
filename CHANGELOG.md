## 1.0.0 "Aurora" - 2026-12-12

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

