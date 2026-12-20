---
name: requirements-authoring
description: Read before authoring, reviewing or filing any TurfGPS FR or NFR.
---

# Requirements authoring

The `analyst` owns this skill and the corpus. Review every record against these rules.

## The record

Use a `##` heading followed by fenced fields in the category file.

````markdown
## FR-000 — Cap candidates promoted to full evaluation

```
Statement:    The system shall promote no more candidate zones to full
              evaluation than the cap defined under
              `CalculationSpecification.md § Bounding the candidate set`.
Category:     Candidate identification
Source:       SPECIFICATION.md § Candidate zone identification
Priority:     MUST
Verification: test — a corridor holding more qualifying zones than the cap
              promotes exactly the cap
Acceptance:   given a corridor containing more qualifying zones than the
              configured cap, when candidates are promoted, then exactly the
              cap proceeds
Status:       to-build
Depends-on:   FR-018
Volatility:   proposed-constant — the cap is a proposed default with nothing
              measured behind it
Risk:         An unbounded promotion breaks the per-journey call budget.
Resolved-by:  #14, #15
```
````

| Field | Rule |
|---|---|
| `FR-###` / `NFR-###` + title | Three digits and a short imperative title |
| `Statement` | One sentence using `shall`, `should` or `may` |
| `Category` | Exact registered name determining the file |
| `Source` | `Document.md § Section` that imposes the obligation. A constant's source alone is insufficient. Separate sources with `;` |
| `Priority` | One MoSCoW value below |
| `Verification` | One method keyword and what it proves |
| `Acceptance` | Use given/when/then or the method's form below |
| `Status` | One status below |
| `Depends-on` | Prerequisite requirement codes separated by `;` or `none` |
| `Volatility` | Mandatory for records authored from 7 August 2026. Use `settled` or cite the basis after `proposed-constant`, `unverified-fact` or `open-question` |
| `Risk` | Consequence of incorrect implementation. Required for `MUST` and safety paths |
| `Rationale` | Required for apparently arbitrary statements and human judgement, otherwise optional |
| `Resolved-by` | Derived from `TRACEABILITY.md`, never hand-edited. Story numbers `#14, #15` or `—` |

Keep `Risk` and `Rationale` as short as the argument allows. Split records arguing two outcomes.

**Layout.** Start values at column 15, indent continuations 14 spaces and greedily wrap new text at 78. Start each `Acceptance` criterion and each `;`-separated entry on a new line. Keep each citation intact with trailing punctuation even past 78. Rewrap existing fields separately from content edits.

**Statuses.** `draft` → `to-build` → `implemented-unverified` → `implemented-verified`, plus `retired`. The analyst advances drafts once all batch questions are decided and logged, without Owner sign-off (`ADR-0001 § D6`). Only the affected draft waits on an open Owner question. Derive both `implemented-` states from the tree. Never write legacy `approved`. Status describes progress only. Track builds on the board.

## Registers

Only the analyst extends the category and physical-object term registers in `docs/Requirements/README.md`. Flag unregistered categories or nouns without substituting near matches. Upstream documents are exempt from the term register. Preserve source nouns in reported speech.

## Obligation and priority are separate

`shall` obliges, `should` expects compliance unless deviation is justified, `may` permits. Build order is `MUST` `P0`, `SHOULD` `P1`, `COULD` `P2`. A `COULD` may use `shall`. Keep `WON'T-now` as a decided exclusion and never file a story.

## The 29148 checklist

Rewrite on any rejection.

| Check | Reject when |
|---|---|
| Necessary | Removing it still allows every documented need to be met |
| Appropriate | An implementation choice goes beyond the need without a binding decision cited from `Architecture.md § Technology decisions` |
| Unambiguous | Vague words (*appropriate, reasonable, efficient, user-friendly, as needed, etc.*) or unclear pronouns |
| Complete | Applicability requires another record (cited constants and `Depends-on` are fine) |
| Singular | `and` or `or` joins independently testable outcomes |
| Feasible | `Architecture.md § Data sources and constraints` sources lack required data |
| Verifiable | No pass/fail method or `human-judgement` despite a threshold |
| Correct | The cited section fails to support it. Raise a question |
| Conforming | RFC-2119 capitals, missing citation document, repeated constant, unregistered category or missing required field |

## Verification methods

| Method | Evidence |
|---|---|
| `test` | Automated test |
| `analysis` | Recorded calculation |
| `inspection` | File and section examined |
| `demonstration` | Scenario walked |
| `human-judgement` | Named judge's recorded verdict against a named standard |

First check `CalculationSpecification.md`. Allow `human-judgement` only if you can neither find nor derive a threshold there. Never invent one. Name the judge and standard in the record. Record what you checked in `Rationale`, label stories `human-verified` and always escalate to the Owner (`team-protocol § Escalation and human judgement`).

## IDs and citations

- Reserve `FR-000` and `NFR-000` for examples. Start at `001`. Allocate highest ever issued plus one from `Next free:` in `docs/Requirements/README.md`. Never change or reuse IDs.
- Cite `Document.md § Section` with the full heading, or `Document.md § D3` for a leading stable ID. Use code spans in prose and bare citations in `Source` and `Depends-on`.
- Repair all citations when renaming or splitting headings, in the same change (`docs/README.md § Conventions`).

## Three overrides

1. Cite constants. Never copy numbers from `CalculationSpecification.md` into statements or criteria. State relations only if they survive value changes.
2. Never make a proposed constant a `MUST`. Require reading configuration and carrying provenance (`safety-path-checklist § The proposal boundary`).
3. Never infer Turf mechanics. Take untraceable claims to the Owner as questions and omit them from records (`safety-path-checklist § Domain facts are verified, not inferred`).

## Acceptance criteria

- **Functional** — given/when/then per branch including failure. More than about three indicates multiple requirements.
- **Non-functional** — metric / cited threshold / condition. Never quote the threshold.
- **Inspection** — artefact / property / location.
- **Human-judgement** — what the judge examines and the standard applied.

## The corpus — `docs/Requirements/`

| Path | Contents |
|---|---|
| `README.md` | Registers, ID ledger, folder invariants |
| `INDEX.md` | Table per category covering every ID ever issued |
| `<category>.md` | One kebab-case file per category, always ascending by ID |
| `TRACEABILITY.md` | Requirement ↔ story |
| `DECISIONS.md` | Every resolved ambiguity and its ladder rung |

Records govern all derived indexes. Conflicting rows are stale. Retain retired records in place with `Status: retired`, their index rows and frozen `Resolved-by`. Stories live only in GitHub issues, Epics only in Milestones. Store only numbers and Milestone names here, never content or status. Transcribe story → requirement from issue `Resolves:` lines. Report directional mismatches as findings, never silently fix them.
