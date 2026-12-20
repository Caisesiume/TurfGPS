# Team

How work on TurfGPS is planned, built, reviewed and merged. It replaced `DELIVERY.md` on #210, as `adr/ADR-0005-lean-team.md` records. The rules every agent follows are the `team-protocol` skill; this page is the shape. Skills are read as files — `.claude/skills/<name>/SKILL.md` — because no agent holds the Skill tool.

## The team

| Agent | Model | Job |
|---|---|---|
| `engineering-lead` | fable | Plans and assigns every ticket, syncs the team, and is the only agent that talks to the Owner. Writes no product code. The session's default agent. |
| `analyst` | inherit | Requirements → stories with acceptance criteria and `Blocked by:` edges. Keeps `Requirements/` and its `DECISIONS.md`. Never invents scope. |
| `backend-dev` | inherit | The Go service, PostGIS and operations — one ticket at a time, in its own worktree from `origin/main`. |
| `frontend-dev` | inherit | The React client, built to `DESIGN.md`. |
| `critic` | inherit | Reviews one PR through the lenses the lead names and posts the one ruling as TheReviewNinja. |
| `safety-sentinel` | inherit | Mandatory when `diff-domains.sh` flags a safety path. Rule-based; its blocking findings need no falsifier. |

At most two reviewers per PR: the critic, and the sentinel on a safety path. Mechanical work is a script, never an agent.

## The flow

1. The analyst puts stories on the board, with acceptance criteria and dependency lines.
2. `board-sync.sh` reconciles statuses and promotes Ready by `dependents.sh`.
3. The lead takes a Ready ticket, picks the developer by stack, sets `In progress` and dispatches by reference only.
4. The developer implements, tests and documents, runs `gates.sh`, then tries to break the change: at least one falsifier per acceptance criterion, recorded in the PR body. Then it opens the PR.
5. The lead dispatches `safety-sentinel` if a safety path is touched, and the critic with at most two lenses from the table below.
6. The sentinel posts its verdict, and the critic posts the ruling and the GitHub review, both through `post-review.sh`. Blocking findings each carry a falsifier.
7. A remand fixes only the blocking findings. A PR still blocked after cycle 3 goes to the Owner, with the open findings and a recommendation.
8. The lead automatically merges eligible PRs, including safety PRs, through `merge.sh` (ADR-0007). Merge one at a time. Run `board-sync.sh` and verify `gates` and `migrations` on the resulting `main` commit before merging the next PR.

| Change | Lenses |
|---|---|
| docs | accuracy, references |
| Go | correctness, security |
| SQL / migration | data integrity, security |
| web | states, accessibility, design |
| scripts / CI | correctness, supply chain |

Every agent answers in the typed envelope — at most 25 lines of YAML with a `choice`, `score` or `p_true` — and the thresholds in `team-protocol § Thresholds — act, look again, or ask` decide whether to act, look again or ask. That is the Jev pattern the Owner chose on #210: typed answers and thresholds, built with our own agents, no new vendor.

## Scripts

| Script | What it answers |
|---|---|
| `scripts/loop/fingerprint.sh engineering-lead` | has anything moved since the lead last looked — the first thing every wake runs |
| `scripts/team/board-sync.sh` | the board made true to GitHub: Done, In review, Ordered Revision, Backlog → Ready. Dry run unless `--apply` |
| `scripts/loop/dependents.sh` | who waits on `#N`; with `--all`, which stories are free |
| `scripts/loop/diff-domains.sh` | a diff's domains, its candidate lenses, and the safety paths among its files |
| `scripts/team/gates.sh` | every gate the change owes, as one typed result: pass, fail or incomplete |
| `.github/workflows/gates.yml` | `gates.sh --ci` on every pull request and every push to `main` (see #325 below), on a GitHub-hosted runner carrying what the reference host lacks: a C compiler for the race detector and a container runtime for the image test. Where it and a local run disagree, the runner's result is authoritative — a local `unrun`, or a red naming a missing host capability, is the host's; a red on the runner is a defect in the tree — the change's, or one the host had been hiding. Its `migrations` job runs `scripts/db/migrate-verify.sh` against a throwaway PostGIS service container (#153), and its `valhalla` job runs the routing adapter's integration tests against a Valhalla built from a committed OpenStreetMap extract, on every pull request touching routing (#6). Making `gates` and `migrations` required status checks is branch protection the Owner sets |
| `scripts/db/migrate-verify.sh` | what a directory of migrations does on a real PostGIS: each apply, each verify part as pass, fail or unreached, each rollback's exit status on two runs beside what it actually dropped, and anything left behind. It creates and drops its own database, refuses a host that is not loopback, and runs in CI only — the reference host has no PostgreSQL |
| `scripts/team/post-review.sh` | the one way a verdict, ruling or review is posted. The only user of `GH_JUDGE_TOKEN`; refuses a moved head, an approval under `awaiting-human`, and an approval on a safety path without a passing safety verdict at that head; never merges |
| `scripts/team/merge.sh` | the one way an agent merges, and only the lead runs it. Dry run unless `--apply`; under the default account, never `GH_JUDGE_TOKEN`. Refuses a PR that is not open, not by `Caisesiume`, at a moved head, labelled `awaiting-human` or `owner-merge`, without a TheReviewNinja `APPROVED` review at the head, without `gates` and `migrations` successful there, or on a safety path without a passing safety verdict there. Merges with a merge commit pinned by `--match-head-commit` |
| `scripts/gates/size-ratchet.sh` | no agent or skill past its baseline, and all of them under 100 KB together |

For #325, `gates.sh --ci BASE_SHA TESTED_SHA` compares the PR base with the tested merge commit, or the push's `before` SHA with the pushed tip. CI skips the 55 mutations only if `scripts/loop/claim.sh`, `scripts/loop/tests/claim-table.sh` and `scripts/loop/tests/claim-table-mutations.sh` are all unchanged. An unavailable comparison runs the full suite. The regular claim tests always run in CI. The job summary shows the decision and the step log gives elapsed seconds per gate and suite. Local `gates.sh --all` remains exhaustive.

`scripts/loop/claim.sh` and `scripts/loop/owed-work.sh` stay in the repository but are not part of the flow.

## Escalation and human judgement

The Owner decides safety rule changes, accessibility classification, requirements verified by `human-judgement` and artifacts from untrusted authors. See `team-protocol § Escalation and human judgement` for other triggers. Only the lead asks, with options, a recommendation and impact. Record the question, answer and scope on the issue or PR. Capture consequential decisions in an ADR.

At each handoff, including `needs_owner`, check the record against the proposed change. Ask only about new or materially changed questions. Apply `awaiting-human` to the item immediately, even before a PR exists, and to every affected PR, including those opened later. While any applicable question is unanswered, reviewers may recommend but cannot approve. Keep any `owner-merge` hold until the Owner explicitly releases it, independently of answers.

Once all applicable decisions are recorded, clear `awaiting-human`, send the decision references to the developer and reviewers and resume at the next step without a merge prompt. Verify the change implements the decision. A new head needs fresh review, applicable safety pass and CI. An explicit hold still blocks merge.

## Setting up a machine

- `GH_JUDGE_TOKEN` in the environment holds TheReviewNinja's token. Nothing but `post-review.sh` reads it, and that script checks the login before it posts.
- Allow `bash scripts/team/post-review.sh *` in the session's permissions. Machine-local settings are not in the repository.
- `gh` is authenticated as Caisesiume for everything that is not a judgment.
- Remote control is per user: `/config`, enable it for all sessions, so the lead's questions reach the Owner's phone.

## Measured

After each merge the lead posts one line on #205: the PR, its cycles, each ruling's `p_ready`, and the tokens it cost. That log is what the thresholds are re-tuned from, and what decides whether this shape stays.
