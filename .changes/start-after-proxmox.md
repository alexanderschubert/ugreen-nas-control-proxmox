---
type: fix
---
Boot: a first installation enables the service for the next boot (it stayed off, so the page was gone after a reboot), it starts after the Proxmox services, waits up to two minutes for the Proxmox API and systemd keeps trying every 5 seconds.
