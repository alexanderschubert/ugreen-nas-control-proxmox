---
type: fix
---
LEDs: the service asks the LED controller again for up to 16 seconds when its identity does not come back right after a start (0x0000), so the LED control is not left off until the next restart.
