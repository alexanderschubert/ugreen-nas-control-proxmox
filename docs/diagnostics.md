# Diagnostics

`ugreen-nas-proxmox -diag` (as root, on the box) prints one Markdown block for a bug report and exits. Paste the whole output with the model and what you expected.

It reads and writes nothing but its output: the Super-I/O is only read (chip id, watchdog, power-on registers), the LED controller's identity is read, and the front-panel pad registers are read where the model has them. It can run beside the service; the hardware lock keeps the accesses apart.

Content: version, vendor and model, Proxmox product and version, OS, kernel, BIOS, state of the service, which of the kernel modules `it87`, `it87_wdt`, `i2c_i801`, `i2c_dev` and `ugreen_leds` are loaded, a list of Checks (a loaded `it87_wdt` or `it87`, an LED controller or fan chip that could not be read, an armed BIOS watchdog, an unreadable front panel; "none found" when there is nothing), and the readings behind them.

Not in it: host name, serial numbers, MAC and IP addresses, pool and disk names.

Not done: the longer scans of the Unraid plugin's `diag --full-scan` (I2C bus scan, PCI listing), and the other commands of `ugreen-nas-ctl`.
