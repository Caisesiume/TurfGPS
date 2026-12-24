# ADR-0010 — Standalone development and local lookup

**Status** Accepted by the Owner on 2026-12-24.

## Context

The Owner asked to replace the standing team and preserve the files defining TurfGPS. The old role prompts and mandatory handoffs repeated context across sessions. A code graph cannot establish a requirement, and a design document cannot establish the current callers of a function.

## Decision

One operator implements and verifies a scoped change. No permanent roles, scheduled agent loop, typed handoffs, role thresholds or automatic reviewer fan-out. Bring in independent review at the PR boundary. This replaces the staffing and dispatch provisions of ADR-0005. The operator inherits the lead's merge responsibilities under ADR-0007. The trust boundary, Owner decisions, CI checks and independent safety and approval requirements remain in effect.

Keep the canonical project files in place. Retrieve sections by heading, identifier and line. Use a private, filtered SpannerCG index to navigate committed source. Independently verify the affected paths in the working tree. Retire the prior instructions to [the archive](../archive/agents/README.md).

## Consequences

The [operating guide](../TEAM.md) is sufficient for a fresh checkout. Document search requires no dependency installation. Graph lookup requires pinned local dependencies and can miss dynamic calls or excluded files. Neither lookup sees uncommitted changes. The operator stays responsible for following cross-references, testing and checking evidence. Git records both the previous instructions and their replacement.
