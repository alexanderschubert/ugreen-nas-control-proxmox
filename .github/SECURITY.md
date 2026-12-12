# Security

The service has no login and listens on `127.0.0.1` by default. Reach it through an SSH tunnel or a reverse proxy that logs in; do not bind it to a
network address without one. It runs as root because it needs `/dev/port` and `/dev/i2c-N`.

Report a problem privately through GitHub's "Report a vulnerability" (Security tab), not as a public issue.
