# Page inside the Proxmox Backup Server web interface

The page is a service of its own. `ugreen-nas-proxmox -gui-install` makes it appear **inside** the Backup Server web interface:
a menu entry "UGREEN NAS Control" in the navigation tree and a button with the logo and the name in the header at the top right, next to the other buttons and in their style and size, that opens the page in a window. The entry shows the page in a frame. If the header cannot take a button, a small button at the bottom left is the way in.

Status: **confirmed on a Backup Server** (4.2.15) in the header and the navigation tree (screenshots of a DXP2800; the dashboard tile has not been seen). The interface has no plug-in mechanism, so the entry is a patch of its script and may need
adjustments to the real interface. Reports of what you see (and of the browser console) belong in a model report.

## What `-gui-install` does

1. Appends a block of JavaScript, between the markers `BEGIN`/`END ugreen-nas-control-proxmox`, to
   `/usr/share/javascript/proxmox-backup/js/proxmox-backup-gui.js`. The original is kept in `/var/lib/ugreen-nas-control-proxmox/gui-backup/`.
2. Writes an apt hook (`/etc/apt/apt.conf.d/99ugreen-nas-control-proxmox`) that puts the block back after a package update replaced the script.
3. Switches the service to HTTPS on port 8444 with the server's certificate (`/etc/proxmox-backup/proxy.pem` and `proxy.key`) and the
   Proxmox login: `/etc/default/ugreen-nas-control-proxmox`.

Then `systemctl restart ugreen-nas-control-proxmox` and reload the web interface (Ctrl+F5).

## Dashboard widget

`-gui-install` also adds a tile "UGREEN NAS Control" to the dashboard of the Backup Server (`pbsDashboard`, a panel with a column layout; the tile is
added at the end). It is a frame on `widget.html` of the service, as wide as the other tiles and in the grey of their panels (#262626 in the dark theme, no border or rounded corners): the case front with the LED colours on the left in its tall form (as on the
Overview page, at most 300 px wide), the fan, the temperatures, the SSDs and the links to the pages beside it, centred against the height of the case; in a narrow frame everything stands in one column. A click on a link asks the web interface (`postMessage`, only from the page's own origin) to open the page in a window at that view, and the
tile reports its height so the panel fits. The tile follows the design of the Unraid plugin's dashboard tile.

## Login

The browser sends the Proxmox ticket cookie (cookies are shared between the ports of one host). The service asks the local API
(`/api2/json/access/permissions`, with the cookie) whether the ticket is valid and who the user is. If the API refuses that, the service asks
the way the web interface renews its own ticket (`POST /api2/json/access/ticket` with the ticket as the password) and accepts only an answer that
names the user of the cookie. A refused ticket is explained in the journal (`login check refused a ticket …`, with the API's answer, never the ticket)
and in the page's error text.

- Reading the page needs a valid ticket.
- Changing settings needs a user from `-admin` (default `root@pam`) and a request from the page's own origin.
- At start the service checks that the API refuses a request without a ticket and one with a made-up ticket; if not, it does not start with this login.
- Only the web interface of the same host may frame the page (`frame-ancestors`).

Open `https://<server>:8444/` once in the browser if it warns about the certificate, then reload the web interface.
Port 8444 has to be reachable from the browser; without the Proxmox login nothing is shown.

## Remove

```bash
ugreen-nas-proxmox -gui-remove
systemctl restart ugreen-nas-control-proxmox
```

This restores the script, removes the apt hook and puts the service back on `127.0.0.1:8444`. Removing the package does the same.

## Proxmox VE

`ugreen-nas-proxmox -gui-install` also works on Proxmox VE. It appends a block to `/usr/share/pve-manager/js/pvemanagerlib.js` (original kept, apt hook as above) that puts a button "UGREEN NAS Control" with the logo into the header, in the style of the button next to it, and opens the page in a window. If the header takes no button within 20 seconds after the login, the small button at the bottom left stays as the way in. There is no entry in the resource tree and no dashboard tile: the tree of Proxmox VE lists nodes, guests and storage, and its structure has not been looked at on a real interface.

The VE package already starts the service with HTTPS (certificate of the node, `/etc/pve/local/pve-ssl.pem`) and the login `-auth pve`, so `-gui-install` writes the same arguments again. `-gui-remove` takes the block out and puts the package default back (not localhost). Removing the package does it too.

Status: **confirmed on Proxmox VE 9.3.1** (DXP2800): the button sits next to "Dokumentation" and opens the page in a window. The header of VE is one container whose first button, "UI neu laden", counts as drawn and visible but has no width, so the block takes the first button that is drawn, visible and has a width as its reference. The block writes what it found to the browser console (`ugreen-nas-control-proxmox: …`). Reports of what you see belong in a model report, with that console output.
