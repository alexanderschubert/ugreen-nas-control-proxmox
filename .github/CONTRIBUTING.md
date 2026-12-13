# Contributing

Bug reports, model reports, ideas and code are welcome. Be kind.

This is the Proxmox VE and Backup Server variant of the [Unraid plugin](https://github.com/ugreen-nas-control/ugreen-nas-control). Code taken from there
(MIT) keeps its origin in the commit message and in [docs/porting-plan.md](../docs/porting-plan.md).

## Setup

```bash
git clone https://github.com/ugreen-nas-control/ugreen-nas-control-proxmox && cd ugreen-nas-control-proxmox
git switch next
make test
make demo
```

`make test` runs what CI runs (gofmt, `go vet`, tests). `make demo` serves the page with made-up numbers on `127.0.0.1:8444`, no hardware and no root.
Go 1.22 or newer; nothing else is needed.

## Branches

Feature PRs target `next`; `main` holds stable code, reached only by the promotion PR `next` -> `main`, and a push there builds the release. Roles and the release flow: [docs/releasing.md](../docs/releasing.md#branches).

## Workflow

1. Branch from `next`: `fix/issue-<n>` for an issue, else `<type>/<topic>` (`feat/led-identify`).
2. One topic per PR, one commit whose subject is the PR title. Rebase on `next` right before you open it.
3. Several PRs touching the same lines: stack them or send one PR. No parallel PRs on the same lines.
4. Add one fragment `.changes/<slug>.md` ([format](../.changes/README.md)), or ask for the label `no-changelog` when none is needed.
5. `make test` before you push. A UI change: look at it with `make demo`.
6. PR title: `type(scope): summary`, for example `feat(led): identify a bay`. Types: `feat`, `fix`, `model`, `docs`, `chore`.
7. The PR body is plain paragraphs: what changes and why, what the tests cover, credit, what is not established, `Refs #n`. End with a `Validation:` line
   saying what ran, that it was AI-assisted where it was, and what was not tried on hardware.

## Rules

- Never edit `CHANGELOG.md` or a version number; the release does.
- Hardware evidence: test one thing at a time, check that the registers are restored, name the model, the BIOS and the artifact you tested, and say
  whether you saw it (a fan, a LED) or only read it back.
- Anything that writes fan or LED registers needs the label `needs hardware test` until a device confirmed it.
- A new write path keeps the safety rules: off by default, a floor, state kept in memory and on tmpfs, hand-back on every exit, tests with a fake chip.
- Comments only for facts the code cannot show: register sources, safety invariants and why they hold, deliberate deviations.
- Docs: current facts only, no history, one home per fact, links elsewhere.
- AI-assisted PRs are fine if you tested the result and say so.

## Labels

- Type, matching the `.changes` fragment type: `bug` = fix, `enhancement` = feat, `model` = model, `documentation` = docs, `chore` = chore. `no-changelog`: the
  CI guard skips the fragment check. The guard reads the labels when its job runs, so a label set after the PR was opened counts after a re-run of the failed job.
- Area, one per component: `area: fans` (controller, fan test, chip access, sensors), `area: leds`, `area: ui` (web page, API, settings),
  `area: install` (package, systemd), `area: site` (README), `area: tooling` (CI, scripts). Set from the changed paths and not removed again.
- Status: `needs hardware test`, `release`, `waiting for reply`, `on hold`, `waiting for release` (merged into `next`, not yet in a release).
- Other: `model-report`, `good first issue`, `help wanted`, `dependencies`.

## Contributor credit

Credit code, research, reports, reviews and testing in the fragment (`[login](https://github.com/login)`, never `@login`). When you take over or squash work, keep
the original authors and co-author trailers.
