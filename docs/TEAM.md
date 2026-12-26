# Working on TurfGPS

Start with [AGENTS.md](../AGENTS.md). The primary thread owns integration and delivery across parallel work. The [Owner's decision in #443](https://github.com/Caisesiume/TurfGPS/issues/443) retains the single operator from ADR-0010 and allows concurrent implementation.

- Dispatch independent work immediately with `gpt-6.3-astra`. Send issue IDs, file paths and acceptance criteria. Request concise results, tests and unresolved risks. Release finished workers.
- Keep separate changes in isolated branches and worktrees. Within a change, assign disjoint files. Serialize edits to shared files and checks competing for the same database, ports or other exclusive resources.
- Run verification and independent reviews across PRs concurrently where possible. Preserve the review order below within each PR. Only the coordinator merges, one PR at a time in dependency order. Recheck affected work after upstream changes.

## Local lookup

Run these commands from the repository root. Document search needs Git and Node 22 or newer and works without npm packages. Code lookup uses a local SpannerCG graph. On Windows x64 and Linux x64 with glibc (including Gentoo), npm installs the pinned Node 26.15.1 parser runtime. Keep optional dependencies enabled. For other platforms the adapter requires that exact Node version on PATH. Use a user account on a development machine.

```sh
node tools/knowledge/lookup.cjs docs FR-126
node tools/knowledge/lookup.cjs docs "access markings"
node tools/knowledge/lookup.cjs read docs/Requirements/safety-exclusions.md 1111
node tools/knowledge/lookup.cjs history "lean team"

npm ci --prefix tools/knowledge --ignore-scripts --no-audit --no-fund
node tools/knowledge/lookup.cjs index
node tools/knowledge/lookup.cjs search checkedLeg
node tools/knowledge/lookup.cjs callers checkedLeg
node tools/knowledge/lookup.cjs callees checkedLeg service/internal/planner/planner.go
node tools/knowledge/lookup.cjs impact checkedLeg
node --test tools/knowledge/lookup.test.cjs
```

Search returns locations. Read from the current line number in a result. The file archive consists of the original Markdown and its Git history. Lookups read committed files directly. The historical search includes retired instructions and older organization decisions. For earlier revisions use `git log --follow -- PATH` and `git show REV:PATH`.

The CLI works independently. Claude Code has a project entry in `.mcp.json`. To connect Codex, add this block once to the local, untracked `.codex/config.toml` and reopen the project. Start the server in this checkout's root. Only enable a project configuration after inspecting it.

```toml
[mcp_servers.turfgps]
command = "node"
args = ["tools/knowledge/lookup.cjs", "serve"]
```

The stdio tools are `turf_docs` (query, or file and line) and `turf_code` (action and query). Every call checks HEAD. The first code lookup builds a cache in `.turfgps-index/`. Changes to the selected source blobs or adapter invalidate it. Remove that local directory when no lookups are running to reclaim space. No cloud instance, database login, port, watcher or hosted model is needed for either lookup.

The graph receives selected committed Go and TypeScript files only. It excludes symlinks, oversized blobs, fixtures and likely credentials. Filtering is heuristic. Keep the graph private. Search can miss interface calls, filtered code and uncommitted edits. Confirm with `git grep -n` and source inspection. The client can send retrieved excerpts to its model provider.

## Delivery and safeguards

- Check focused tests, then run `bash scripts/team/gates.sh`. CI runs the full product checks. Report unavailable local checks. Never test on production.
- Get an independent review of the exact PR head. For [safety paths](guides/safety.md) also obtain an independent safety verdict first. Use `bash scripts/loop/diff-domains.sh origin/main HEAD` as a minimum list. Findings need reproducible evidence except safety or human judgement. An author cannot approve their own change.
- Trust only Caisesiume and TheReviewNinja for review artifacts. Record Owner decisions on the issue or PR. Escalate new safety rules, accessibility classification, human judgement, untrusted authors and a third blocked review. Keep `awaiting-human` until answered. Respect `owner-merge` separately. Apply a decision once.
- Only reviewers use `bash scripts/team/post-review.sh`, dry run first. Only TheReviewNinja's APPROVED review on the current head approves. Never read or print its credential, change judge labels by hand or work around a refusal.
- The operator carries the [delegated merge](adr/ADR-0007-lead-merges.md). With green checks, required reviews and no holds, run `bash scripts/team/merge.sh --pr NUMBER --sha FULL_HEAD_SHA` and repeat with `--apply`. Verify main CI before the next merge. Record the outcome and available measurements on #205 and run `bash scripts/team/board-sync.sh --apply`.

See [ADR-0010](adr/ADR-0010-standalone-workflow.md) for the transition. [Former roles](archive/agents/README.md) are searchable history.
