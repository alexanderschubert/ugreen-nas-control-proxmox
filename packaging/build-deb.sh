#!/bin/sh
# Builds one .deb for amd64 from the finished binary: packaging/build-deb.sh build/ugreen-nas-proxmox pbs|pve
# One package per Proxmox product: the same program, a different name, dependency, service arguments and first-steps hint.
set -eu
bin=${1:?usage: build-deb.sh <binary> pbs|pve}
flavor=${2:?usage: build-deb.sh <binary> pbs|pve}
version=${VERSION:-0.1.0}
case "$flavor" in
pbs) product="Proxmox Backup Server"; dep=proxmox-backup-server; other=pve
	args='-listen 127.0.0.1:8444 -config /etc/ugreen-nas-control/config.json -monitor'
	hint="Start: systemctl enable --now ugreen-nas-control-proxmox, then ugreen-nas-proxmox -gui-install (entry in the web interface) and systemctl restart ugreen-nas-control-proxmox" ;;
pve) product="Proxmox VE"; dep=pve-manager; other=pbs
	args='-listen 0.0.0.0:8444 -config /etc/ugreen-nas-control/config.json -monitor -tls-cert /etc/pve/local/pve-ssl.pem -tls-key /etc/pve/local/pve-ssl.key -auth pve'
	hint="Start: systemctl enable --now ugreen-nas-control-proxmox; the page is on https://<host>:8444 with the Proxmox login; ugreen-nas-proxmox -gui-install adds a button to the web interface header, then systemctl restart ugreen-nas-control-proxmox" ;;
*) echo "flavor must be pbs or pve"; exit 2 ;;
esac
pkg=ugreen-nas-control-$flavor
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
chmod 0755 "$root"
install -D -m 0755 "$bin" "$root/usr/bin/ugreen-nas-proxmox"
install -D -m 0644 packaging/ugreen-nas-control-proxmox.service "$root/lib/systemd/system/ugreen-nas-control-proxmox.service"
install -d -m 0755 "$root/etc/ugreen-nas-control"
install -d -m 0755 "$root/etc/default"
{ sed '/^UGREEN_ARGS=/d' packaging/ugreen-nas-control-proxmox.default; echo "UGREEN_ARGS=\"$args\""; } > "$root/etc/default/ugreen-nas-control-proxmox"
chmod 0644 "$root/etc/default/ugreen-nas-control-proxmox"
install -d "$root/DEBIAN"
cat > "$root/DEBIAN/control" <<CTL
Package: $pkg
Version: $version
Architecture: amd64
Maintainer: UGREEN NAS Control Proxmox <noreply@example.invalid>
Depends: $dep, smartmontools, util-linux
Conflicts: ugreen-nas-control-$other, ugreen-nas-control-proxmox
Replaces: ugreen-nas-control-proxmox
Description: Fan and LED control for UGREEN NAS on $product
 Status page, fan curve and front LEDs for UGREEN NAS devices running
 $product. Fan and LED writing is off until you switch it on.
CTL
echo /etc/default/ugreen-nas-control-proxmox > "$root/DEBIAN/conffiles"
{
  echo '#!/bin/sh'
  echo '# Take the page out of the web interface and the service out of the boot before the program goes away.'
  echo 'set -e'
  echo 'if [ "$1" = remove ] || [ "$1" = purge ]; then'
  echo '  /usr/bin/ugreen-nas-proxmox -gui-remove || true'
  echo '  systemctl disable ugreen-nas-control-proxmox >/dev/null 2>&1 || true'
  echo 'fi'
} > "$root/DEBIAN/prerm"
chmod 0755 "$root/DEBIAN/prerm"
cat > "$root/DEBIAN/postinst" <<PI
#!/bin/sh
set -e
systemctl daemon-reload || true
# A first installation switches the service on for the next boot (it was left off before: the page was gone after a reboot). An upgrade
# keeps what the administrator chose. The service is not started here; the hint says how.
if [ "\$1" = configure ] && [ -z "\$2" ]; then
  systemctl enable ugreen-nas-control-proxmox >/dev/null 2>&1 || true
fi
echo "$hint"
PI
chmod 0755 "$root/DEBIAN/postinst"
mkdir -p build
dpkg-deb --root-owner-group --build "$root" "build/${pkg}_${version}_amd64.deb"
