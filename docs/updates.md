# Updates and channels

The About page can switch the service between two channels, as the Unraid plugin does.

- **stable**: the releases `pbs-vX.Y.Z` and `pve-vX.Y.Z` on GitHub.
- **next**: the rolling prerelease `next-channel`, built from every push to the branch `next` ([releasing.md](releasing.md#channels)). Not for production.

The version of a test build is `X.Y.Z+next.<run>`, newer than the last stable and older than the following one. A local build (`make deb`) is neither.

## What the buttons do

"Check for updates" asks the GitHub API for the newest release of each channel for this product (`pbs` or `pve`, from the installed package).
"Update", "Switch to next" and "Back to stable" install the newest package of the chosen channel:

1. The service downloads the `.deb` of the release (HTTPS, only GitHub hosts, at most 64 MiB, redirects only to GitHub).
2. It checks the SHA-256 sum against the `digest` of the asset that GitHub reports (or the `SHA256SUMS` file of the release) and the control data of the
   package itself (`Package`, `Version`, `Architecture`). A release without a sum is refused.
3. It starts the installation in a transient systemd unit `ugreen-nas-update`: `dpkg -i`, then `ugreen-nas-proxmox -gui-install` if the page is in the web
   interface (so the new page replaces the old one there), then the restart of the service. The unit outlives the restart; the page waits and reloads.
   A failed `dpkg` leaves the old version running and the result in `/var/lib/ugreen-nas-control-proxmox/update/result`.

The settings (`/etc/ugreen-nas-control/config.json`, `/etc/default/ugreen-nas-control-proxmox`) stay as they are.

## What the page shows while it runs

Four steps: download (with a bar, the percentage and the megabytes), check, install and restart. The finished steps are ticked, the running one is
highlighted. During the restart the page asks the service again until it answers; when the new version runs it says "Aktualisierung abgeschlossen" and
reloads once so that it uses the new files. If the version has not changed after about 25 seconds it says so and shows the result of `dpkg`.
Only a page that belongs to a version with this display shows it: the update from the version before it runs without.

## Who may do it

Only a logged-in Proxmox user in `-admin` (default `root@pam`): the switch is a POST, and a service without `-auth` shows the state but installs nothing.
`-update off` in `UGREEN_ARGS` switches it off completely. `-repo owner/name` changes the repository the updates come from; the address before the move (`alexanderschubert/...`) is replaced by the current one.

The trust is in GitHub and the repository owner: the sum comes from the same release as the package. There is no signature yet. Whoever can publish a release of
the repository can publish a package that the service installs as root when an administrator presses the button.

## Requirements

The repository is public (or the updates come from a public mirror), the server may reach `api.github.com`, `github.com` and `objects.githubusercontent.com`
over HTTPS, and `systemd-run` and `dpkg` exist (they do on Proxmox). Without that the page says what failed.

## By hand

```bash
# stable
apt install ./ugreen-nas-control-pbs_X.Y.Z_amd64.deb
# next: the same with the package of the prerelease "next-channel"
```
