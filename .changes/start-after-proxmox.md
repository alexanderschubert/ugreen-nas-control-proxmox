---
type: fix
---
Boot: the service starts after the Proxmox services and waits up to two minutes for the Proxmox API instead of exiting, and systemd keeps trying every 5 seconds, so the page is there after a reboot.
