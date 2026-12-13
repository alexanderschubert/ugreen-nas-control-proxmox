# Releasing

For maintainers. Contributors only need [CONTRIBUTING.md](../.github/CONTRIBUTING.md).

## Branches

- `next` is the development branch. All work goes there: every PR targets it, the Labels workflow retargets a PR opened against `main`.
- `main` holds stable code only. It receives exactly one kind of PR: the promotion `next` -> `main`, once `next` has run stably on a device.
- A push to `main` is a release: the Release workflow builds the packages from `main` (below). Nobody commits to `main` directly.
- Feature PRs never touch `CHANGELOG.md`; the CI `fragments` job fails them unless the branch is `release/*` or the promotion PR from `next`. Each PR adds one fragment
  `.changes/<slug>.md` ([format](../.changes/README.md)) or carries the label `no-changelog`.
- Required status check for branch protection: `ci-ok`.
- Settings on GitHub: a branch ruleset for `main` and `next` (restrict deletions, block force pushes, require a pull request with 0 approvals and only the merge method, require `ci-ok`; no linear history) and "Automatically delete head branches" on. The ruleset keeps `next` from being deleted when it is the head of the promotion PR; the setting removes every other branch after its merge.

## Channels

- **stable**: the releases `pbs-vX.Y.Z` and `pve-vX.Y.Z`, built from `main`. Each has a `SHA256SUMS` file.
- **next**: every push to `next` is published by the `Next channel` workflow as the rolling prerelease `next-channel` (`ugreen-nas-control-<product>_X.Y.Z+next.<run>_amd64.deb` and `SHA256SUMS`). The version is newer than the last stable and older than the following one. The prerelease is replaced on every push; stable assets never are.
- The service switches between the two on the About page.

## When to release

- Next: every push to `next` builds the `.deb` as a workflow artifact (job `go`, artifact `deb`, 14 days). That is the build testers use.
- Stable: when a set of features is confirmed on a device, not per merged PR.
- A patch right away when stable writes hardware wrongly (fans, LEDs) or crashes.
- Before a stable release, install the next build on a real NAS and run the [spike checklist](spike-checklist.md); features that write fan or LED registers need
  a hardware confirmation first (label `needs hardware test`).

## Versions

SemVer `X.Y.Z`.

- Patch: fixes. Minor: features and models. Major: breaking changes only (a settings file that cannot be read any more).
- Fragment types map to the size: `fix` patch, `feat` and `model` minor, `docs` and `chore` none.
- The package version is `VERSION` in the Makefile, the tags are `pbs-vX.Y.Z` and `pve-vX.Y.Z`. `make deb VERSION=X.Y.Z` builds a local one: one package per product, `ugreen-nas-control-pbs` and `ugreen-nas-control-pve`.

## Release

1. Check `next` is green and the fragments in `.changes/` read well.
2. Branch `release/X.Y.Z` from `next`, run `scripts/changes.sh fold X.Y.Z`, set `VERSION ?=` in the `Makefile`, commit, open a PR into `next` and merge it.
3. Install the build of `next` on a real NAS and run the [spike checklist](spike-checklist.md). Once it runs stably:
4. Open the PR `next` -> `main` and merge it with a **merge commit** (`main` then contains every commit of `next`; both stay identical).
5. The push to `main` starts the Release workflow. It runs the tests, reads `VERSION` from the Makefile and, for `pbs` and `pve`, builds `ugreen-nas-control-<product>_X.Y.Z_amd64.deb` and creates the release `ugreen-nas-control-<product> X.Y.Z` with the tag `<product>-vX.Y.Z` on that commit and the CHANGELOG section as notes. A product that already has a release of that version is skipped, so a push without a new version changes nothing.
6. Close the issues labelled `waiting for release` with a link to the release and remove the label.

Docs-only changes can go to `main` the same way (PR into `next`, then promotion); they do not create a release as long as `VERSION` stays.

Rollback: release a new patch with the fix; a published asset is never replaced.
