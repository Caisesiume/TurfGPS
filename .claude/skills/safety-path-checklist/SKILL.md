---
name: safety-path-checklist
description: Read before implementing or reviewing access classification, stop selection, routing exclusions, time budgeting or their constants in TurfGPS.
---

# Safety-Path Checklist

Safety paths include access classification, stop-position selection, routing exclusions, the time ceiling and their constants. Every such diff requires `safety-sentinel` and Owner review (`team-protocol § Escalation and human judgement`).

## The measure of success

> **Not that every zone is classified, but that no zone is classified confidently and wrongly.**

Apply `SPECIFICATION.md § Accessibility scope for the first release`. More coverage at lower confidence is a regression.

## Enforceable exclusions (hard rules — a zone failing any is excluded regardless of Turf value)

- Exclude stops on refused road classes regardless of speed. Require an established limit at or below the stopping maximum. Unknown limits fail. Equality passes only the speed test. Read classes, valid and invalid evidence and the maximum from `SPECIFICATION.md § Enforceable exclusions`. Keep no local copy. A nearby rest area, service road, parking area or exit may qualify, never the high-speed carriageway itself.
- Stop only on roads marked drivable by map data.
- Deny direct road access for incompatible levels or when bridge/tunnel/`layer` data shows no connection.
- Deny access via missing, disconnected or implausibly steep paths.
- Require an actual stop. Never assume capture in motion.
- Enforce `SPECIFICATION.md § Enforceable exclusions` for mapped private or access-restricted areas. Allow a crossing only when no route between two user-entered locations avoids such areas. Show the warned route marked as private and require user confirmation.

Optimize time only within safety constraints. Reviewers must block any trade of safety for time.

## What the data cannot verify — and must not be claimed

Maps rarely establish roadside legality or local manoeuvre safety. Honour recorded restrictions and treat missing information as unknown. Label every stop of unverified legality. Never give an unverified roadside stop the confidence of mapped parking.

## The absolute ceiling

The user's additional-time limit is soft. Its fixed multiple is absolute regardless of zone value. Enforce the multiplier and its sole permitted revision direction from `CalculationSpecification.md § The absolute additional-time ceiling` without copying it here. Recheck after every change during review. Never recommend even a possible breach. Refuse an uncertain stop during review if its conservative upper bound would breach the ceiling.

## The uncertain bucket

Confidence gates eligibility and never enters scoring. Uncertain zones never enter the optimizer's cost model, receive a score, add journey value, influence ranking or count toward stated additional time. Offer them only as reserves after the user rejects a zone. Acceptance must visibly widen the route estimate.

## The proposal boundary

Treat nearly all `CalculationSpecification.md` constants as proposed defaults. Never present proposals as established to users. Manoeuvre timings are uncalibrated and the time model's largest error source.

Never turn proposals into fixed requirements or unexplained literals. Requirements cite names. Code reads configuration and carries documented origins.

## Domain facts are verified, not inferred

Verify Turf mechanics against `Architecture.md § Data sources and constraints` and API self-documentation at `GET https://api.turfgame.com/v5`. Block unsourced domain assertions. `blocktime` differs from takeover time, the Region Lord bonus is global, zone geometry is a single coordinate and `currentOwner` is round-scoped.

## Non-negotiables

- Route to obtain detour cost. Never infer it from geometry.
- Use one routing engine for geometry that must agree, including both car and walk legs of a stop.
- State each model in exactly one document. Never repeat formulas in comments, requirements or other documents.
