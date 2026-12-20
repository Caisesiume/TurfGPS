# ADR-0007 — The lead merges approved, green PRs through a guarded script

**Status:** accepted by the Owner on 2026-10-20 (#229), effective when the original PR merged. Amended effective immediately on 2026-12-20 (#313).
**Sources:** #229 § Owner decision records the original delegation via AskUserQuestion on the lead's recommendation. #313 § Owner decision supersedes only its reserved merge categories. The Owner's decisions govern any discrepancy.
**Relation:** amends ADR-0005’s “No agent merges” clause and narrows ADR-0004 § E1’s human review backstop (§ Consequences). The rest of ADR-0005 and #202 stand.

## Context

Under ADR-0005 the Owner merged every PR. The PR introducing this record was the last under that rule. Under #229 the lead merged eligible PRs but reserved the four sensitive cases and anything awaiting a decision for the Owner to merge. On #313 the Owner chose automatic handoffs through merge.

## Decision

- **The Owner decides once.** Safety rule changes, accessibility classification, requirements verified by human judgement and artifacts from untrusted authors require an Owner decision. Record the question, answer and scope on the issue or PR. Reuse it across handoffs and revisions. Ask only for new or materially changed questions.
- The lead labels the item and every affected PR `awaiting-human` until all applicable questions are answered. Silence leaves approval and merge blocked. Apply `owner-merge` only on the Owner's explicit instruction. This independent hold lasts until the Owner explicitly releases it. An answer alone never releases a hold.
- **After resolution the lead resumes review and merges eligible PRs automatically**, including safety PRs, without another prompt. Merge one at a time through `scripts/team/merge.sh`. Verify green CI on the resulting `main` commit before the next merge.
- The script requires an open PR by `Caisesiume`, neither blocking label and the exact head SHA supplied. At that head the latest TheReviewNinja review must be `APPROVED`, both `gates` and `migrations` must succeed and any safety path flagged by `diff-domains.sh` requires a passing TheReviewNinja safety verdict. Missing evidence fails. An Owner decision waives none of these checks.
- **The merge runs under the default account** (`Caisesiume`), never with `GH_JUDGE_TOKEN`: the judge approves and the author's account merges, so no one identity both judges and lands a change. That separation is held by rule, not by the environment (§ Consequences). The method is a merge commit, pinned to the approved head with `--match-head-commit`.
- **Dry run by default.** `merge.sh` prints the merge it would make; `--apply` makes it.
- **The Owner turns on branch protection for `main`** requiring the `gates` and `migrations` checks: a gate outside any agent's reach, so that `merge.sh` is not the only one. The Owner turned on ruleset 'Protect main' (25508321) requiring `gates` and `migrations` on `main`, 2026-10-20: `gh api repos/Caisesiume/TurfGPS/rules/branches/main` shows it with enforcement active and a `pull_request` rule. It is a repository ruleset, not classic protection, which is why `GET /branches/main/protection` answers 404.

## Consequences

**Gained:** the Owner settles sensitive questions without a second request to merge.

**Given up, stated rather than implied:**

- A last human look before `main` moves. A defect the critic and the runner both missed now lands without one.
- **ADR-0004 § E1's backstop, for every PR the lead merges.** A trusted account under adversarial control can still land a change through review and CI. A decision about scope does not guarantee human review of the final diff.
- **The judge's token and the merging account share one environment.** Every session holds `GH_JUDGE_TOKEN` (`docs/TEAM.md § Setting up a machine`) beside the default account, so the separation in § Decision is held by rule only: a session that disobeys it can both approve and merge.
- The lead must identify pending decisions and honour holds. The script sees labels and cannot detect an omitted label or judge whether an answer still applies. The safety paths in `diff-domains.sh` remain a floor (ADR-0005).
- The checks and the merge are not atomic. The head pin makes GitHub refuse a moved head, but a review, label or verdict that lands between the script's reads and the merge is not seen.
- `merge.sh`'s test stubs `gh`, so it proves the decisions, not the `--jq` filters; those were run live, read-only.

**Reversibility: high.** Reverting the #313 amendment restores #229’s reserved categories. Reverting the original delegation restores Owner-only merges.
