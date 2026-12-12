# Releasing

For maintainers. Contributors only need [CONTRIBUTING.md](../.github/CONTRIBUTING.md).

## Branches

- `main` is the default branch and holds released code only.
- `next` is the development branch. Every PR targets it; the Labels workflow retargets a PR opened against `main`, except `release/X.Y.Z` from this repository.
  That workflow runs from the base branch, so it protects `main` only once it exists there (after the first release).
- Feature PRs never touch `CHANGELOG.md`; the CI `fragments` job fails them unless the branch is `release/*`. Each PR adds one fragment
  `.changes/<slug>.md` ([format](../.changes/README.md)) or carries the label `no-changelog`.
- Required status check for branch protection: `ci-ok`.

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
- The package version is the tag without the `v`. `make deb VERSION=X.Y.Z` builds a local one: one package per product, `ugreen-nas-control-pbs` and `ugreen-nas-control-pve`.

## Release

1. Check `next` is green and the fragments in `.changes/` read well.
2. Branch `release/X.Y.Z` from `next`, run `scripts/changes.sh fold X.Y.Z`, set `VERSION ?=` in the `Makefile` and the file names in the README, commit, open a PR into `main`.
3. Review, then merge with a **merge commit** (`main` and `next` then share history). Merge `main` back into `next` if the release PR changed anything else.
4. Tag the merge commit twice on `main`: `pbs-vX.Y.Z` and `pve-vX.Y.Z`. Each tag is its own release. The Release workflow runs the tests, builds that product's `ugreen-nas-control-<product>_X.Y.Z_amd64.deb` and creates the GitHub release: title `ugreen-nas-control-<product> X.Y.Z`, the CHANGELOG section as notes.
5. Close the issues labelled `waiting for release` with a link to the release and remove the label.

Rollback: release a new patch with the fix; a published asset is never replaced.
