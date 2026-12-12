#!/bin/sh
# Baut ein .deb für amd64 aus dem fertigen Binary: packaging/build-deb.sh build/ugreen-nas-proxmox
set -eu
bin=${1:?usage: build-deb.sh <binary>}
version=${VERSION:-0.1.0}
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
chmod 0755 "$root"
install -D -m 0755 "$bin" "$root/usr/bin/ugreen-nas-proxmox"
install -D -m 0644 packaging/ugreen-nas-control-proxmox.service "$root/lib/systemd/system/ugreen-nas-control-proxmox.service"
install -d -m 0755 "$root/etc/ugreen-nas-control"
install -D -m 0644 packaging/ugreen-nas-control-proxmox.default "$root/etc/default/ugreen-nas-control-proxmox"
install -d "$root/DEBIAN"
cat > "$root/DEBIAN/control" <<CTL
Package: ugreen-nas-control-proxmox
Version: $version
Architecture: amd64
Maintainer: UGREEN NAS Control Proxmox prototype <noreply@example.invalid>
Depends: smartmontools, util-linux
Description: Fan and LED status page for UGREEN NAS on Proxmox VE (prototype)
 Read-only prototype: shows temperatures, fan chip and I2C state and what the
 fan curve would set. Nothing is written to the fan chip or the LEDs.
CTL
echo /etc/default/ugreen-nas-control-proxmox > "$root/DEBIAN/conffiles"
cat > "$root/DEBIAN/prerm" <<'PR'
#!/bin/sh
# Take the page out of the web interface before the program goes away.
set -e
if [ "$1" = remove ] || [ "$1" = purge ]; then
  /usr/bin/ugreen-nas-proxmox -gui-remove || true
fi
PR
chmod 0755 "$root/DEBIAN/prerm"
cat > "$root/DEBIAN/postinst" <<'PI'
#!/bin/sh
set -e
systemctl daemon-reload || true
echo "Start: systemctl enable --now ugreen-nas-control-proxmox  (Seite auf http://127.0.0.1:8444)"
PI
chmod 0755 "$root/DEBIAN/postinst"
mkdir -p build
dpkg-deb --root-owner-group --build "$root" "build/ugreen-nas-control-proxmox_${version}_amd64.deb"
