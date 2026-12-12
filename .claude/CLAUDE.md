# Rules for Claude Code sessions

- Layout: `cmd/` binary, `internal/` Go packages, `web/` page, `packaging/`, `docs/`, `.changes/`. → docs/development.md
- Branches: `next` development, every PR targets it; `main` stable only, reached by the PR `next` -> `main`, whose push builds the releases; never commit to `main`. → docs/releasing.md#branches
- One topic per commit and PR. Ask the maintainer before bumping versions or changing CI or the release flow.
- Before pushing: `make test`. A UI change: look at it with `make demo`.
- Each user-visible change gets `.changes/<slug>.md`; `type` sets the release size. → .changes/README.md
- `CHANGELOG.md` is written by the release only, never in feature work.
- Hardware evidence: test sequentially, verify restoration, name the model, BIOS and tested artifact, and distinguish readback from visual confirmation.
- A write path is off by default, has a floor, keeps its state on tmpfs and hands back on every exit. Label `needs hardware test` until a device confirmed it.
- PR title `type(scope): summary` (`feat`, `fix`, `model`, `docs`, `chore`); one commit whose subject is the PR title; body in plain paragraphs
  ending with a `Validation:` line (what ran, AI-assisted, what was not tried on hardware). Not a draft unless asked.
- PR labels: add by hand the type label that matches the fragment type (`bug`, `enhancement`, `model`, `documentation`, `chore`); the area labels come from the paths;
  `needs hardware test` when registers are written or hardware is unconfirmed. Read the labels back from the PR. → .github/CONTRIBUTING.md#labels
- Code taken from the Unraid plugin (MIT) keeps its origin in the commit message. → docs/porting-plan.md
- Docs: one topic per file, one home per fact, current facts only, no dates or history; a new doc gets a line in docs/README.md.
- Comments: only facts the code cannot show.
- Contributor credit: acknowledge code, research, reports and testing; keep original authors and co-authors when taking work over.
