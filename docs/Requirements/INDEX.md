# Requirements index

One table per category, carrying **a row for every ID ever issued** — retired IDs included, their rows staying after the record is tombstoned. This is the file to skim to see the whole corpus at once, and to `grep` for a single code.

**This index is derived; the record is authoritative.** Where a row here and the record in a category file disagree, the record is right and the row is stale — a librarian finding, fixed here, never fixed by editing the record to match. That is what makes it safe to regenerate this file wholesale without ever reading it as a second source of truth.

Category vocabulary and the ID allocation ledger: `README.md`. Story links: `TRACEABILITY.md`. What a record must contain: `requirements-authoring`.

`Verification` below is the keyword alone; the sentence saying what it proves stays on the record. `Category` is redundant under a category heading and carried anyway, so a `grep FR-001` hit answers the whole question without its surrounding lines.

## Contents

| Category | File | Records |
|---|---|---|
| [Journey definition](#journey-definition) | `journey-definition.md` | `FR-001` – `FR-006`, `FR-012` (7) |
| [Journey initialization](#journey-initialization) | `journey-initialization.md` | `FR-038` – `FR-041`, `FR-055` – `FR-057` (7) |
| [Route alternative generation](#route-alternative-generation) | `route-alternative-generation.md` | `FR-042`, `FR-058` – `FR-060` (4) |
| [Turf data integration](#turf-data-integration) | `turf-data-integration.md` | `FR-019`, `FR-022` – `FR-026`, `FR-028` – `FR-031`, `FR-033` – `FR-037`, `FR-119` – `FR-124` (21) |
| [Zone data fidelity](#zone-data-fidelity) | `zone-data-fidelity.md` | `FR-020`, `FR-021`, `FR-032` (3) |
| [Candidate identification](#candidate-identification) | `candidate-identification.md` | `FR-063` – `FR-065`, `FR-080` (4) |
| [Access classification](#access-classification) | `access-classification.md` | `FR-067`, `FR-068`, `FR-071` – `FR-073`, `FR-075`, `FR-078`, `FR-081` – `FR-085`, `FR-092`, `FR-139` (14) |
| [Route construction](#route-construction) | `route-construction.md` | `FR-086`, `FR-087` (2) |
| [Cost and time composition](#cost-and-time-composition) | `cost-and-time-composition.md` | `FR-008`, `FR-009`, `FR-027`, `FR-062`, `FR-074`, `FR-079`, `FR-093` (7) |
| [Multi-leg budget allocation](#multi-leg-budget-allocation) | `multi-leg-budget-allocation.md` | `FR-050` – `FR-052` (3) |
| [Value model](#value-model) | `value-model.md` | `FR-007` (1) |
| [Objective selection and ranking](#objective-selection-and-ranking) | `objective-selection-and-ranking.md` | `FR-010`, `FR-011` (2) |
| [Recommendation set composition](#recommendation-set-composition) | `recommendation-set-composition.md` | `FR-013` – `FR-018`, `FR-043`, `FR-049` (8) |
| [Recommendation disclosure](#recommendation-disclosure) | `recommendation-disclosure.md` | `FR-047`, `FR-048`, `FR-054`, `FR-066`, `FR-088`, `FR-131` – `FR-133`, `FR-135`, `FR-141` (10) |
| [Hand-off and dispatch](#hand-off-and-dispatch) | `hand-off-and-dispatch.md` | `FR-109` – `FR-115`, `FR-118` (8) |
| [Persistence and staleness](#persistence-and-staleness) | `persistence-and-staleness.md` | `FR-094` – `FR-108`, `FR-116`, `FR-117` (17) |
| [Safety exclusions](#safety-exclusions) | `safety-exclusions.md` | `FR-044` – `FR-046`, `FR-053`, `FR-061`, `FR-069`, `FR-070`, `FR-076`, `FR-077`, `FR-089` – `FR-091`, `FR-125` – `FR-130`, `FR-134`, `FR-136` – `FR-138`, `FR-140`, `FR-142` – `FR-146` (28) |
| [Coverage and data quality](#coverage-and-data-quality) | `coverage-and-data-quality.md` | `NFR-006` (1) |
| [Data currency and confidence](#data-currency-and-confidence) | `data-currency-and-confidence.md` | `NFR-002` (1) |
| [Classification correctness](#classification-correctness) | `classification-correctness.md` | `NFR-007` (1) |
| [Outbound rate compliance](#outbound-rate-compliance) | `outbound-rate-compliance.md` | `NFR-001` (1) |
| [Privacy](#privacy) | `privacy.md` | `NFR-008` – `NFR-018` (11) |
| [Runtime and deployment shape](#runtime-and-deployment-shape) | `runtime-and-deployment-shape.md` | `NFR-003` – `NFR-005` (3) |

**164 requirements, in 23 categories.** Sections below follow the register's order in `README.md`, not the ID order — a category's records are contiguous in its own file, never across the corpus. A category on the register with no records filed yet has no file and no section here; the register in `README.md` is the full list of legal names, and a name's absence from this page means unfiled, never illegal.

**152 rows read `to-build`, six read `draft` and six read `implemented-verified`.** `FR-145` was restated later on 7 December 2026 on the lead's rulings on PR #308 as `DECISIONS.md § RD-097` records them, its title naming its predecessor, and `FR-144`'s fourth criterion widened; no status moved. `FR-145` and `FR-146`, filed on 7 December 2026 on the Owner's decision and the lead's rulings on PR #308 as `DECISIONS.md § RD-096` records them, were filed `to-build`; the same pass restated `FR-144` to pass over only the reasons it names, and amended the statements of `FR-125`, `FR-128` and `FR-142` to point at that list, and no status moved. `FR-144` was widened on 6 December 2026 on the Owner's answer on PR #308 as `DECISIONS.md § RD-095` records it, to a closed way, a way and a marked site's member the load cannot read, and the same pass amended the statements of `FR-125`, `FR-128` and `FR-142` to except what it loads past; no status moved. `FR-144`, filed on 6 December 2026 on the Owner's decision on PR #306 as `DECISIONS.md § RD-094` records it, was filed `to-build`; the same pass amended `FR-128`'s statement to except an area relation `FR-144` loads past, and its status did not move. `FR-142` and `FR-143` were restated again on 16 November 2026 on the lead's rulings in `DECISIONS.md § RD-092`, a marked site with a perimeter member reopening no member and a parking area such a site names withheld from every offer however drawn and whatever its own keys, and neither status moved. `FR-143` was restated on 16 November 2026 on the Owner's answers in `DECISIONS.md § RD-091`, from a parking point read for `FR-140` alone to a position withheld from every offer, and its status did not move. `FR-143`, filed on 16 November 2026 on the Owner's answers on `DECISIONS.md § RD-089`'s edges as `DECISIONS.md § RD-090` records them, was filed `to-build`; the same answers amended `FR-142`, whose status did not move. `FR-142`, filed on 16 November 2026 on the Owner's ruling on #303 as `DECISIONS.md § RD-089` records it, was filed `to-build`. `NFR-005` was classified `implemented-verified` on 16 November 2026 from `main` at `afbb1f6`, after PRs #225 and #227 closed #224 and #26: the client is built by `vite build` (`web/package.json:11`) to files only, and its two criteria are proved by `web/test/nfr-005-static-serving.test.ts:320` and `:328`, that every request the static host answered was a file read and the build output carries nothing a host would execute, and by `:345` and `:352`, that the built client loads from that host and its first call reaches the real service over HTTP; the test builds and runs the service binary and skips nothing, and runs under `scripts/team/gates.sh`'s web gate. `FR-007`, `FR-008` and `FR-009` were classified `implemented-verified` on 15 November 2026 from `main` at `f54ee08`, after PRs #289, #290 and #291 built #7, #8 and #9. `FR-008`: the cost is `service/internal/planner/cost.go:135`, taken at `:154`, and its two criteria are proved by `service/internal/planner/cost_test.go:102` and `:172`. `FR-009`: the stop's time enters the duration at `service/internal/planner/cost.go:116`, and its two criteria are proved by `service/internal/planner/stoptime_test.go:37` and `:79`. `FR-007`: the value is `service/internal/planner/value.go:68`, over the set `:44` returns, and its two criteria are proved by `service/internal/planner/value_test.go:93` and `:142`. No production path yet builds a journey alternative, so each is proved at the unit the stories built, which is what each record obliges. `FR-004` was classified `implemented-verified` on 15 November 2026 from `main` at `4851688`, after PR #287 built #3: the check is `service/internal/planner/waypoints.go:33`, called at `service/internal/planner/planner.go:540`, and its two criteria are proved by `service/internal/planner/waypoints_test.go:94` and `:160`. `FR-012` was classified `implemented-verified` on 15 November 2026 from `main` at `76960a2`, after PR #281 built #5: the guard is `service/internal/planner/planner.go:662`, called at `:487`, and its three criteria are proved by `service/internal/planner/returntoorigin_test.go:19`, `:74` and `:118` and `service/internal/httpapi/journeys_test.go:222`. `FR-140` and `FR-141`, filed on 15 November 2026 on the safety verdict at PR #274's head `7272346` and the Owner's decisions as `DECISIONS.md § RD-078` and `DECISIONS.md § RD-077` record them, were filed `to-build`. `FR-138` and `FR-139`, filed on 15 November 2026 on the safety verdict on PR #274 and the Owner's decisions as `DECISIONS.md § RD-074` and `DECISIONS.md § RD-073` record them, were filed `to-build`. `FR-136` and `FR-137`, filed on 15 November 2026 on the safety verdict on PR #274 and the Owner's scoping answer as `DECISIONS.md § RD-069` and `DECISIONS.md § RD-070` read it, were filed `to-build`. `FR-129` … `FR-135`, filed on 15 November 2026 on the Owner's decision on #248 recorded as `DECISIONS.md § RD-067`, split: `FR-131`, `FR-132`, `FR-133` and `FR-135` were filed `to-build`, and `FR-129`, `FR-130` and `FR-134` `draft`, each resting on an edge of that ruling put to the Owner; the Owner answered all three the same day, recorded as `DECISIONS.md § RD-068`, and the three moved `draft` → `to-build`. `FR-126` … `FR-128`, filed on 5 November 2026 on the Owner's decisions on PR #251, were filed `to-build`, as `FR-125` was on 22 October 2026 on the Owner's decision on PR #246. `FR-119` … `FR-124`, filed on 20 October 2026 from the Owner's zone-sync decision on #20, stay `draft` until `Architecture.md § Retrieving zones` carries that decision through the amendment the Owner approved on 20 October 2026. Batch 6 — `FR-094` … `FR-118` and `NFR-008` … `NFR-018` — was authored, de-conflicted and moved `draft` → `to-build` by `@requirements-engineer` under `ADR-0001 § D6` before it was filed on 28 August 2026, its remaining questions logged in `DECISIONS.md` as `RD-010` … `RD-040` — **thirty-one entries**, seventeen at the filing pass and the rest added by the three revisions PR #135's review produced, which `README.md § ID allocation ledger` blocks and dates; it is the first batch this index has taken whose rows have never held `draft` in a committed state. Batch 5 — `FR-058` … `FR-093`, `NFR-006` and `NFR-007` — was filed on 7 August 2026 and moved `draft` → `to-build` on 14 August 2026, `@requirements-engineer` recording the transition itself under `ADR-0001 § D6` with the batch's seven remaining questions logged in `DECISIONS.md`. Every row filed before it moved the same way: batch 4 — `FR-038` … `FR-054` — was signed off on 6 August 2026 and all seventeen moved from `draft` **straight to `to-build`**, as batch 3b did earlier the same day, as batch 3 did on 4 August 2026 and as batches 1 and 2 each did on the day they were filed, and `FR-055` … `FR-057` moved the same way on 7 August 2026. `approved` stays unreachable while `@requirements-reconciler` is dormant, and no record in this corpus has ever held it. **Nothing in this column says how far the build has got** — that question is answered by following `Resolved-by` to the stories, never by a value written here. See `README.md § Corpus state`.

**128 rows name at least one story in `Resolved-by`, and 36 read `—`.** `FR-145`, added on 7 December 2026, was filed with #301, and `FR-146`, added the same day, with #310, filed in the same pass; each is transcribed from the issue's `Resolves:` line. `FR-144` gained #303 on 6 December 2026, transcribed from the issue's `Resolves:` line as amended in the same pass. `FR-144`, added on 6 December 2026, was filed with its story, #301, transcribed from the issue's `Resolves:` line as amended in the same pass. `FR-143`, added on 16 November 2026, was filed with its stories, #276 and #303, each gaining a criterion. `FR-142`, added on 16 November 2026, was filed with its story, #303; the same pass gave `FR-128` #301, #302 and #303 and `FR-129` #300, each transcribed from the issue's `Resolves:` line. `FR-063` … `FR-093`, `NFR-006` and `NFR-007` gained #73 … #105, one apiece, on 16 November 2026, and `NFR-005` gained #224 beside #26, each transcribed from the issue's `Resolves:` line, which took the rows reading `—` from sixty-nine to thirty-six. `FR-058` … `FR-062` gained #68 … #72 on 15 November 2026, transcribed the same way, which took them from seventy-four to sixty-nine. `FR-140` and `FR-141`, added on 15 November 2026, were filed with their stories, #276 and #278, each gaining a criterion. `FR-138` and `FR-139`, added on 15 November 2026, were filed with their stories, #276, and #277 and #278. `FR-136` and `FR-137`, added on 15 November 2026, were filed with their story, #275. `FR-129` … `FR-135`, added on 15 November 2026, were filed with their stories, #271 and #273, in one pass, and `FR-125` gained #271, which changes its third and fourth criteria's refusal between two locations the user entered into a warned leg. `FR-126` and `FR-127`, added on 5 November 2026, were filed with #248 and `FR-128` with its own story, #253, which was split on 15 November 2026 on the lead's ruling, so `FR-128` carries #292 and #293 as well; `FR-125`, added on 22 October 2026, was filed with its story, #248. On 14 November 2026 #248 was split: its stopping-position criteria went to #256, which takes `FR-127` whole, and the access-marking table and route check the Owner ruled for went to #255. The six added on 20 October 2026 were filed with their stories, #232 and #233, in one pass. The sixty-two were allocated in six passes — eighteen on 2 August 2026, the twenty-one batch-3 rows on 4 August 2026, the three batch-3b rows and seventeen batch-4 rows on 6 August 2026, and three more on 7 August 2026, each allocation following its batch's sign-off as a pass of its own — and thirteen epics and fifty-nine stories carry them. **The rows naming a story and the rows reading `to-build` are no longer the same set**, which is the visible consequence of the transitions above: the 149 that read `to-build` include thirty-six that name no story here. `—` says *not yet allocated* here and never *unknown*, and **the thirty-six are one population**: batch 6. Batch 5's thirty-eight all name a story since 16 November 2026 — their story pass ran on 14 August 2026, story creation following `to-build` and not the reverse (`ADR-0001 § D6`), and what the column lacked until then was the transcription of #68 … #105, not a story pass. Batch 6's thirty-six are a story pass that is **not due at all**, under the Owner's sequencing directive that the platform is specified before stories are made — their `—` is deliberate rather than pending, and `README.md § ID allocation ledger` records it as the third reading this column's em-dash has carried. Which stories, and which epic each requirement sits under, is `TRACEABILITY.md`; this column is a view of its first table.

## Journey definition

`journey-definition.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-001` | Plan a journey from an origin to a destination | Journey definition | MUST | to-build | test | #1, #2 |
| `FR-002` | Plan a journey with intermediate destinations | Journey definition | MUST | to-build | test | #2 |
| `FR-003` | Visit mandatory waypoints in the order entered | Journey definition | MUST | to-build | test | #2 |
| `FR-004` | Preserve the entered mandatory-waypoint set | Journey definition | MUST | implemented-verified | test | #3 |
| `FR-005` | Require a destination | Journey definition | MUST | to-build | test | #4 |
| `FR-006` | Plan journey travel as travel by car | Journey definition | MUST | to-build | test | #6 |
| `FR-012` | Require an intermediate destination on a return to the origin | Journey definition | MUST | implemented-verified | test | #5 |

## Journey initialization

`journey-initialization.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-038` | Plan no journey without an additional-time limit the user entered | Journey initialization | MUST | to-build | test | #41 |
| `FR-039` | Derive no additional-time limit from the journey's length | Journey initialization | MUST | to-build | test | #42 |
| `FR-040` | Admit an additional-time limit anywhere in the realistic range | Journey initialization | MUST | to-build | test | #43 |
| `FR-041` | Present neither end of the realistic range as unusual | Journey initialization | SHOULD | to-build | test | #48 |
| `FR-055` | Open the planner with no additional-time limit entered | Journey initialization | MUST | to-build | test | #60 |
| `FR-056` | Refuse an additional-time limit that is not positive | Journey initialization | MUST | to-build | test | #58 |
| `FR-057` | Impose no maximum admissible additional-time limit | Journey initialization | SHOULD | to-build | test | #59 |

## Route alternative generation

`route-alternative-generation.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-042` | Search for alternatives whatever the size of the stated limit | Route alternative generation | MUST | to-build | test | #49 |
| `FR-058` | Generate more than one general road route | Route alternative generation | MUST | to-build | test | #68 |
| `FR-059` | Produce general road routes that are different drives | Route alternative generation | MUST | to-build | human-judgement | #69 |
| `FR-060` | Build on more than the fastest conventional route | Route alternative generation | SHOULD | to-build | test | #70 |

The second-hole debt recorded in `README.md § ID allocation ledger` — that nothing in the corpus obliges the system to produce more than one alternative — names this category as its home, and `FR-058`'s `Rationale` addresses it by name without settling it. Whether the debt is discharged or narrowed is `@requirements-engineer`'s and is not answered on this page.

## Turf data integration

`turf-data-integration.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-019` | Address every Turf API request to the current API version | Turf data integration | MUST | to-build | inspection | #18 |
| `FR-022` | Refresh the local zone copy from a scheduled background job | Turf data integration | MUST | to-build | test | #20 |
| `FR-023` | Resolve a route corridor's zones against the local copy | Turf data integration | MUST | to-build | test | #27 |
| `FR-024` | Plan against a mid-refresh or stale local copy | Turf data integration | MUST | to-build | test | #33 |
| `FR-025` | Build bounding-box requests against the permitted area product | Turf data integration | COULD | to-build | test | #21 |
| `FR-026` | Answer no ownership question from the local zone copy | Turf data integration | MUST | to-build | inspection | #29, #232 |
| `FR-028` | Decide the user's own holdings by membership in the held-zone list | Turf data integration | MUST | to-build | test | #23 |
| `FR-029` | Determine region lordship once, from a single region response | Turf data integration | MUST | to-build | test | #24 |
| `FR-030` | Carry an absent ownership field as absent | Turf data integration | MUST | to-build | test | #22 |
| `FR-031` | Do not read an absent ownership field as a zone never taken | Turf data integration | MUST | to-build | test | #31 |
| `FR-033` | Plan no journey for lack of zone data only where no copy is held | Turf data integration | MUST | to-build | test | #33 |
| `FR-034` | Record a result as built from data stale beyond a bound | Turf data integration | MUST | to-build | test | #35 |
| `FR-035` | Update dateCreated on zones the local copy already holds | Turf data integration | MUST | to-build | test | #38 |
| `FR-036` | Treat an absent zone type as ordinary data | Turf data integration | MUST | to-build | test | #39 |
| `FR-037` | Determine a zone's country where the region subkey is absent | Turf data integration | COULD | to-build | test | #40 |
| `FR-119` | Request the zone feed from a scheduled background job | Turf data integration | MUST | draft | test | #232 |
| `FR-120` | Request only zone-feed items newer than the latest one processed | Turf data integration | SHOULD | draft | test | #232 |
| `FR-121` | Store the zone of each complete zone-feed item new to the copy | Turf data integration | MUST | draft | test | #232 |
| `FR-122` | Record an unstorable zone-feed item instead of storing it | Turf data integration | MUST | draft | test | #232 |
| `FR-123` | Start each month's all-zones refresh until one completes | Turf data integration | MUST | draft | test | #233 |
| `FR-124` | Issue no all-zones request once the month's refresh has completed | Turf data integration | MUST | draft | test | #233 |

`NFR-001` and `NFR-002` were filed under this category on 3 August 2026 and moved out the same day, to `Outbound rate compliance` and `Data currency and confidence`, on the Owner's ruling that a `Category` never spans both kinds — see `README.md § Category register`. Their rows are under those two headings below, and nothing about either record changed in the move but its `Category` field.

## Zone data fidelity

`zone-data-fidelity.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-020` | Derive no per-zone extent from the nominal zone size | Zone data fidelity | MUST | to-build | inspection | #29 |
| `FR-021` | Measure the distance between two zones for that pair | Zone data fidelity | MUST | to-build | test | #34 |
| `FR-032` | Assume no minimum distance between two zones | Zone data fidelity | MUST | to-build | test | #30 |

## Candidate identification

`candidate-identification.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-063` | Bound a corridor set by the corridor half-width | Candidate identification | MUST | to-build | test | #73 |
| `FR-064` | Promote no more candidates to full evaluation than the cap | Candidate identification | MUST | to-build | test | #74 |
| `FR-065` | Record where the promotion cap bound | Candidate identification | MUST | to-build | test | #75 |
| `FR-080` | Apply the configured maximum walking distance as a bound | Candidate identification | MUST | to-build | test | #91 |

`FR-064` carries the obligation the reserved-ID worked example in `requirements-authoring` illustrates. The example is `FR-000` and is fictional in its identity alone; the duty it draws on is created here, and the two are not the same record. See `README.md § ID allocation ledger` for why the example's number is reserved.

## Access classification

`access-classification.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-067` | Assign exactly one access class to every classified candidate | Access classification | MUST | to-build | test | #77 |
| `FR-068` | Choose the validation regime from the direct-access tolerance | Access classification | MUST | to-build | test | #83 |
| `FR-071` | Send an established level or barrier failure to the park-and-walk branch | Access classification | SHOULD | to-build | test | #86 |
| `FR-072` | Classify uncertain where the direct-access evidence is ambiguous | Access classification | MUST | to-build | test | #87 |
| `FR-073` | Measure a candidate's access route to the zone's coordinate | Access classification | MUST | to-build | test | #88 |
| `FR-075` | Build no access path from a way the data bars to pedestrians | Access classification | MUST | to-build | test | #90 |
| `FR-078` | Validate every leg of a multi-zone walking route | Access classification | MUST | to-build | test | #93 |
| `FR-081` | Assign a confidence level to every access estimate | Access classification | MUST | to-build | test | #98 |
| `FR-082` | Classify a low-confidence access estimate as uncertain | Access classification | MUST | to-build | test | #100 |
| `FR-083` | Admit park-and-walk only on a routed path and an obtained elevation profile | Access classification | MUST | to-build | test | #92 |
| `FR-084` | Keep uncertain candidates out of the optimization | Access classification | MUST | to-build | test | #101 |
| `FR-085` | Classify a zone accessible only on an identified connection | Access classification | MUST | to-build | test | #79 |
| `FR-092` | Identify a stopping position rather than manufacture one | Access classification | MUST | to-build | test | #78 |
| `FR-139` | Record a stopping position the user places on the map as one the user chose | Access classification | SHOULD | to-build | test | #277, #278 |

Thirteen records at first filing, which makes this the corpus's second-largest category behind `Turf data integration`. **It is not the whole of the access model**, and the neighbours are worth naming because a reviewer checking access coverage will otherwise read one file and stop: the exclusions that refuse a class sit under `Safety exclusions`, the pricing of a validated stop under `Cost and time composition`, what the user is told about an uncertain estimate under `Recommendation disclosure`, and the judged correctness bar over all of them under `Classification correctness`. Each line is drawn on the register in `README.md`.

## Route construction

`route-construction.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-086` | Route a detour's cost through the proposed stopping position | Route construction | MUST | to-build | test | #103 |
| `FR-087` | Reuse no candidate's detour cost across journeys | Route construction | MUST | to-build | test | #104 |

## Cost and time composition

`cost-and-time-composition.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-008` | Measure journey cost as time added to the journey without Turf stops | Cost and time composition | MUST | implemented-verified | test | #7 |
| `FR-009` | Charge stop time to the journey even where no detour is driven | Cost and time composition | MUST | implemented-verified | test | #8 |
| `FR-027` | Exclude blocktime from stop time | Cost and time composition | MUST | to-build | test | #32 |
| `FR-062` | Keep the general-route deviation separable from the Turf stop time | Cost and time composition | SHOULD | to-build | test | #72 |
| `FR-074` | Compute access cost from the routed path and its elevation profile | Cost and time composition | MUST | to-build | test | #89 |
| `FR-079` | Price a park-and-walk stop over the set of zones it serves | Cost and time composition | MUST | to-build | test | #94 |
| `FR-093` | Compute both halves of a stop against one resolved stopping position | Cost and time composition | MUST | to-build | test | #105 |

`FR-027` is the first record in the corpus whose `Source` document differs from the document its category's other records cite: it is sourced from `Architecture.md § Player data` and filed under `Cost and time composition`. That is not a filing error and is not to be normalized — `Source` is where the obligation comes from, `Category` is the subsystem it binds.

## Multi-leg budget allocation

`multi-leg-budget-allocation.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-050` | Allocate the budget across legs before optimizing any leg | Multi-leg budget allocation | MUST | to-build | test | #46 |
| `FR-051` | Size each leg's share in proportion to its baseline driving time | Multi-leg budget allocation | SHOULD | to-build | test | #53 |
| `FR-052` | Return an unused share to a pool for the remaining legs | Multi-leg budget allocation | SHOULD | to-build | test | #55 |

`FR-050` … `FR-052` were authored proposing `Cost and time composition` and filed here on `@requirements-engineer`'s assignment of 6 August 2026, the register entry being added in the same pass. The two categories are mirrors — that one composes a cost from its components, this one decomposes an allowance into shares — and the reasoning is on the register in `README.md`, not here.

## Value model

`value-model.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-007` | Derive a journey's Turf value from the zones it captures | Value model | MUST | implemented-verified | test | #9 |

## Objective selection and ranking

`objective-selection-and-ranking.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-010` | Do not prefer a journey alternative for its zone count | Objective selection and ranking | MUST | to-build | test | #10 |
| `FR-011` | Balance value against cost from the individual user's preferences | Objective selection and ranking | MUST | to-build | test | #11 |

## Recommendation set composition

`recommendation-set-composition.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-013` | Offer more than one journey alternative | Recommendation set composition | MUST | to-build | test | #12 |
| `FR-014` | Do not offer two indistinguishable journey alternatives | Recommendation set composition | MUST | to-build | test | #13 |
| `FR-015` | Do not offer an alternative beaten outright by another | Recommendation set composition | SHOULD | to-build | test | #14 |
| `FR-016` | Offer alternatives that differ in ways a user would act on | Recommendation set composition | MUST | to-build | human-judgement | #17 |
| `FR-017` | Do not withhold alternatives for a missing kind of alternative | Recommendation set composition | MUST | to-build | test | #15 |
| `FR-018` | Do not withhold a compliant alternative for its lower Turf value | Recommendation set composition | MUST | to-build | test | #16 |
| `FR-043` | Offer a zone-capturing within-limit alternative where one was produced | Recommendation set composition | MUST | to-build | test | #47 |
| `FR-049` | Offer an above-limit alternative only where value justifies it | Recommendation set composition | MUST | to-build | human-judgement | #57 |

## Recommendation disclosure

`recommendation-disclosure.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-047` | Present an above-limit alternative as a stretch alternative | Recommendation disclosure | MUST | to-build | test | #45 |
| `FR-048` | Name what the stated limit was exceeded for | Recommendation disclosure | MUST | to-build | test | #52 |
| `FR-054` | Present the additional time for the journey as a whole | Recommendation disclosure | SHOULD | to-build | test | #54 |
| `FR-066` | Tell the user where the promotion cap shaped the result | Recommendation disclosure | SHOULD | to-build | test | #76 |
| `FR-088` | State the material uncertainty in an access estimate | Recommendation disclosure | SHOULD | to-build | test | #102 |
| `FR-131` | Identify every marked stretch of a warned leg | Recommendation disclosure | MUST | to-build | test | #271 |
| `FR-132` | Show each marked stretch of a warned leg on the map | Recommendation disclosure | MUST | to-build | test | #273 |
| `FR-133` | Warn that a warned route includes private property and should be reconsidered | Recommendation disclosure | MUST | to-build | test | #273 |
| `FR-135` | Owner judgement — a warned route's private stretches and warning are unmistakable | Recommendation disclosure | MUST | to-build | human-judgement | #273 |
| `FR-141` | Show a stop the user places on an uncertain candidate's marker as uncertain | Recommendation disclosure | SHOULD | to-build | test | #278 |

`FR-047`, `FR-048` and `FR-054` were authored proposing `Recommendation set composition` and filed here on `@requirements-engineer`'s assignment of 6 August 2026, the register entry being added in the same pass. That category disclaims presentation in its own scope line, so the three could not have filed there; the reasoning is on the register in `README.md`, not here.

## Hand-off and dispatch

`hand-off-and-dispatch.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-109` | Hold each hand-off target's waypoint limits as configuration | Hand-off and dispatch | MUST | to-build | inspection | — |
| `FR-110` | Size the first dispatch from the intermediate-waypoint allowance | Hand-off and dispatch | MUST | to-build | test | — |
| `FR-111` | Carry the portion's last Turf stop in the destination slot | Hand-off and dispatch | SHOULD | to-build | test | — |
| `FR-112` | Reduce a refused hand-off rather than abandon it | Hand-off and dispatch | MUST | to-build | test | — |
| `FR-113` | Tell the user what a hand-off may drop, before it is made | Hand-off and dispatch | MUST | to-build | test | — |
| `FR-114` | Leave the stored plan unchanged by a hand-off | Hand-off and dispatch | MUST | to-build | test | — |
| `FR-115` | Offer hand-off only to the target named for the first release | Hand-off and dispatch | MUST | to-build | test | — |
| `FR-118` | Dispatch each Turf stop at its stopping position | Hand-off and dispatch | MUST | to-build | test | — |

## Persistence and staleness

`persistence-and-staleness.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-094` | Keep a confirmed plan reopenable within its retention bound | Persistence and staleness | MUST | to-build | test | — |
| `FR-095` | Add a new stored plan without displacing an existing one | Persistence and staleness | MUST | to-build | test | — |
| `FR-096` | Retain with a stored plan the state a later re-solve needs | Persistence and staleness | MUST | to-build | test | — |
| `FR-097` | Judge a later review against the allowance retained with the plan | Persistence and staleness | MUST | to-build | test | — |
| `FR-098` | Hold no zone ownership in a stored plan | Persistence and staleness | MUST | to-build | test | — |
| `FR-099` | Record with each stored plan when it was computed | Persistence and staleness | MUST | to-build | test | — |
| `FR-100` | Require no identity to retrieve a plan by its plan code | Persistence and staleness | MUST | to-build | test | — |
| `FR-101` | Make a stored plan's plan code available from its list entry | Persistence and staleness | SHOULD | to-build | test | — |
| `FR-102` | Identify each listed stored plan by origin, destination and date | Persistence and staleness | MUST | to-build | test | — |
| `FR-103` | Answer an expired plan code and an unrecognised one alike | Persistence and staleness | MUST | to-build | test | — |
| `FR-104` | Extend a stored plan's rolling retention within its ceiling | Persistence and staleness | MUST | to-build | test | — |
| `FR-105` | Open a stored plan without the wizard and without the Turf API | Persistence and staleness | MUST | to-build | test | — |
| `FR-106` | Present a reopened stored plan exactly as it was confirmed | Persistence and staleness | MUST | to-build | test | — |
| `FR-107` | Refresh a reopened plan's volatile data after it is on screen | Persistence and staleness | MUST | to-build | test | — |
| `FR-108` | Tell the user a round has rolled over before they act on the plan | Persistence and staleness | MUST | to-build | test | — |
| `FR-116` | Carry a stale-data marking through storage and retrieval | Persistence and staleness | MUST | to-build | test | — |
| `FR-117` | Re-evaluate a reopened plan's stops and report an adverse or unverifiable outcome | Persistence and staleness | MUST | to-build | test | — |

## Safety exclusions

`safety-exclusions.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `FR-044` | Derive the absolute ceiling from the stated additional time | Safety exclusions | MUST | to-build | test | #44 |
| `FR-045` | Offer no journey alternative above the absolute ceiling | Safety exclusions | MUST | to-build | test | #50 |
| `FR-046` | Reject a configured ceiling multiplier above the permitted maximum | Safety exclusions | MUST | to-build | test | #51 |
| `FR-053` | Test the limit and the ceiling against the sum across all legs | Safety exclusions | MUST | to-build | test | #56 |
| `FR-061` | Test the stated limit and the ceiling against the whole additional time | Safety exclusions | MUST | to-build | test | #71 |
| `FR-069` | Reject a direct-access tolerance above the permitted value | Safety exclusions | MUST | to-build | test | #84 |
| `FR-070` | Require compatible levels and no barrier for direct road access | Safety exclusions | MUST | to-build | test | #85 |
| `FR-076` | Exclude an absent, disconnected, or implausibly steep access path | Safety exclusions | MUST | to-build | test | #95 |
| `FR-077` | Let no zone's value admit an unsafe or infeasible access route | Safety exclusions | MUST | to-build | test | #96 |
| `FR-089` | Propose no stop on a road the exclusions refuse | Safety exclusions | MUST | to-build | test | #80 |
| `FR-090` | Reject a maximum stopping speed above the permitted value | Safety exclusions | MUST | to-build | test | #81 |
| `FR-091` | Plan no journey while an owed enforcement constant is unconfigured | Safety exclusions | MUST | to-build | test | #97 |
| `FR-125` | Route no driving leg through a private or access-restricted way or barrier | Safety exclusions | MUST | to-build | test | #248, #255, #256, #271 |
| `FR-126` | Bound the private run that reaches a location the user entered | Safety exclusions | MUST | to-build | test | #248, #256 |
| `FR-127` | Serve no stopping position past a private or access-restricted way or barrier | Safety exclusions | MUST | to-build | test | #256 |
| `FR-128` | Treat the ways inside an area marked private or access-restricted as marked | Safety exclusions | MUST | to-build | test | #253, #292, #293, #301, #302, #303 |
| `FR-129` | Produce a warned leg where nothing avoids a marking between two locations the user entered | Safety exclusions | MUST | to-build | test | #271, #300 |
| `FR-130` | Keep every avoidable marking off a warned leg | Safety exclusions | MUST | to-build | test | #271 |
| `FR-134` | Confirm no journey holding a warned leg until the user confirms its warning | Safety exclusions | MUST | to-build | test | #273 |
| `FR-136` | Hold a stopping position the system offered as the system's once the user accepts it | Safety exclusions | MUST | to-build | test | #275 |
| `FR-137` | Offer no zone taken from a stop behind a marking that no warned leg FR-129 admits reaches | Safety exclusions | MUST | to-build | test | #275 |
| `FR-138` | Offer no stopping position the system chose behind a private or access-restricted way or barrier | Safety exclusions | MUST | to-build | test | #276 |
| `FR-140` | Serve no stopping position the system chose on a parking area marked private or access-restricted | Safety exclusions | MUST | to-build | test | #276 |
| `FR-142` | Treat what a site relation marked private or access-restricted groups as marked | Safety exclusions | MUST | to-build | test | #303 |
| `FR-143` | Offer no stopping position the system chose at a parking area that a marked site relation names | Safety exclusions | MUST | to-build | test | #276, #303 |
| `FR-144` | Load past a feature the access-marking load cannot read whole for a named reason, reporting it | Safety exclusions | MUST | to-build | test | #301, #303 |
| `FR-145` | Make no access-marking load current whose passed-over count jumps past its predecessor's by more than the skip margin | Safety exclusions | MUST | to-build | test | #301 |
| `FR-146` | Hold the area enclosed by the closing rings of a marked area relation the access-marking load passes over | Safety exclusions | SHOULD | to-build | test | #310 |

The category triples in one pass and its subject widens with it: `FR-044` … `FR-046` and `FR-053` are the time ceiling, and the eight added here are the enforceable exclusions — the other half of the scope line the register has carried since consolidation. `FR-069`, `FR-090` and `FR-091` are configuration records rather than behaviour at solve time, and they sit here because the constants they guard are the exclusions' own; each states a direction or an absence and none states a figure.

## Coverage and data quality

`coverage-and-data-quality.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `NFR-006` | Fall access confidence with the evidence behind the estimate | Coverage and data quality | MUST | to-build | test | #99 |

## Data currency and confidence

`data-currency-and-confidence.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `NFR-002` | Lower confidence as the Turf data behind a recommendation ages | Data currency and confidence | SHOULD | to-build | test | #36 |

`NFR-002` and `NFR-006` are the two halves the register separates by trigger: age against thinness. Both are filed now, adjacent on this page and in separate files, which is the arrangement the two scope lines were written to produce.

## Classification correctness

`classification-correctness.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `NFR-007` | Classify no zone confidently and wrongly | Classification correctness | MUST | to-build | human-judgement | #82 |

## Outbound rate compliance

`outbound-rate-compliance.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `NFR-001` | Hold outbound Turf calls within the API's published limits | Outbound rate compliance | MUST | to-build | test | #28 |

## Privacy

`privacy.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `NFR-008` | Keep the plan code out of every log the service writes | Privacy | MUST | to-build | test | — |
| `NFR-009` | Hold no Turf username in a stored plan | Privacy | MUST | to-build | test | — |
| `NFR-010` | Make a plan code unpredictable | Privacy | MUST | to-build | inspection | — |
| `NFR-011` | Read the plan code's length and alphabet from configuration | Privacy | MUST | to-build | inspection | — |
| `NFR-012` | Rate-limit plan retrieval per caller | Privacy | MUST | to-build | test | — |
| `NFR-013` | Bound a stored plan's retention by both clocks | Privacy | MUST | to-build | test | — |
| `NFR-014` | Delete a stored plan once its expiry has passed | Privacy | MUST | to-build | test | — |
| `NFR-015` | Keep the plan code out of every log the reverse proxy writes | Privacy | MUST | to-build | inspection | — |
| `NFR-016` | Record a retrieval attempt without recording the plan code | Privacy | MUST | to-build | inspection | — |
| `NFR-017` | Read the per-caller retrieval limit and window from configuration | Privacy | MUST | to-build | inspection | — |
| `NFR-018` | Bound what a hand-off carries to the target application | Privacy | MUST | to-build | test | — |

## Runtime and deployment shape

`runtime-and-deployment-shape.md`

| ID | Title | Category | Priority | Status | Verification | Resolved-by |
|---|---|---|---|---|---|---|
| `NFR-003` | Build the service as one self-contained executable | Runtime and deployment shape | MUST | to-build | test | #19 |
| `NFR-004` | Run the service as one long-running process | Runtime and deployment shape | MUST | to-build | inspection | #25 |
| `NFR-005` | Serve the client as static files | Runtime and deployment shape | MUST | implemented-verified | test | #26, #224 |

## Reading the Verification column

**The split across the corpus is 149 `test` · 10 `inspection` · 5 `human-judgement`**, which is 164. `FR-145` and `FR-146` added one `test` each on 7 December 2026 (`DECISIONS.md § RD-096`), each with a pass/fail a test can show: whether a load passing over more than the current load's count and the skip margin fails, and whether the closing rings of a marked area relation passed over are held; `FR-144`'s `Verification` was restated the same day to add the load that fails on a reason it does not name, and its keyword did not move. `FR-144`'s `Verification` was restated on 6 December 2026 (`DECISIONS.md § RD-095`) to the features the widening adds, and its keyword did not move. `FR-144` added one `test` on 6 December 2026, with a pass/fail a test can show: whether a load holding an area relation it cannot read whole completes, warns and counts it, and keeps its member ways' markings. `FR-142`'s and `FR-143`'s `Verification` were restated again on 16 November 2026 (`DECISIONS.md § RD-092`), `FR-142`'s to add a member way lying outside a perimeter member's area and carrying a permissive key, and `FR-143`'s to add a parking area drawn as an area and a position carrying a permissive key of its own, and neither keyword moved. `FR-143`'s `Verification` was restated on 16 November 2026 (`DECISIONS.md § RD-091`) to whether such a position is offered at all, and its keyword did not move. `FR-143` added one `test` on 16 November 2026, with a pass/fail a test can show: whether a position the system offered at a parking point a marked site relation names is served once accepted. `FR-142` added one `test` on 16 November 2026, with a pass/fail a test can show: whether a leg runs along what a marked site relation groups. `FR-140` and `FR-141` added two `test` on 15 November 2026, each with a pass/fail a test can show: whether an accepted position on its own marking is served, and whether a placed stop is shown as uncertain. `FR-138` and `FR-139` added two `test` on 15 November 2026, each with a pass/fail a test can show: what is offered, and what the plan holds after a placement. `FR-136` and `FR-137` added two `test` on 15 November 2026, each with a pass/fail that routing data built from a test extract can show. `FR-129` … `FR-135` added six `test` and one `human-judgement` on 15 November 2026: `FR-135` judges whether a warned route's private stretches and warning are clear, which the Owner's ruling asks and no threshold in `CalculationSpecification.md` measures. `FR-125` added one `test` on 22 October 2026 and `FR-126` … `FR-128` three more on 5 November 2026, and none of the four is `human-judgement`: each has a pass/fail that routing data built from a test extract can show. `FR-119` … `FR-124` added six `test` on 20 October 2026 and no `human-judgement`: each has a pass/fail a scheduler, a clock and a fixture can show. Batch 6 added thirty `test` and six `inspection` on 28 August 2026 — `FR-109`, `NFR-010`, `NFR-011`, `NFR-015`, `NFR-016` and `NFR-017` — and **added no `human-judgement`, which is the first batch since batch 3b to return that zero and the first to return it at this size.** The look was run per record as the skill requires; what the batch offers is discipline rather than quality — a key that must not be guessable, a code that must not reach a log, a row that must be gone — and each has a crisp pass/fail with no standard of judgement in it, so the judged method was never in play. The six `inspection` records are chosen methods and not tests not yet written, and the revision's three enlarge the reason rather than repeat it: `FR-109` and `NFR-011` examine a configuration for figures that must not be literals in code and `NFR-017` does the same for the per-caller limit and its window; `NFR-010` examines a code path from its entropy source to the value written, which no black-box run can distinguish from a well-disguised counter; `NFR-015` examines a reverse-proxy configuration whose defect is an **absent** directive, which a run against a proxy configured for the run cannot show; and `NFR-016` examines the derivation producing an attempt's identifier, irreversibility being a property of how a value was made and not one any single value exhibits. Batch 5 added thirty-six `test` and two `human-judgement` on 7 August 2026 — `FR-059` and `NFR-007` — and is the first batch to file more than one judged record, doubling the corpus's count of them. It added no `inspection`. Batch 4 added sixteen `test` and one `human-judgement` on 6 August 2026, and `FR-055` … `FR-057` three further `test` the same day. `FR-055`'s `Verification` was amended twice on 7 August 2026 — its second half before the record's signature and its first half after — and **its keyword moved on neither**, so the split is untouched by both: this column carries the keyword alone, and a change to what the method proves leaves no trace here by design. The record is where that sentence is read, and `README.md § ID allocation ledger` is where the two amendments are told apart.

`inspection` appears in this index for the first time with batch 3 — `FR-019`, `FR-020`, `FR-026` and `NFR-004` — and it is a chosen method rather than a test not yet written. Each of the four names the artefact examined, the property that must hold and where a reader confirms it, in the form `requirements-authoring § Acceptance-criteria form` requires; none is wrapped in given/when/then, because nothing is executed and a criterion narrating a run nobody performs can never fail. `NFR-004` is the first record in the corpus whose kind and whose method point at different criterion forms, and it takes the method's — which is the rule that section states, not an exception made for it.

`human-judgement` on `FR-016`, `FR-049`, `FR-059` and `NFR-007` is likewise not a placeholder for a method not yet chosen: each of the four names the judge and the standard applied. What the keyword means, how a story resolving such a record is labelled, and why a fabricated metric would be worse, are in `requirements-authoring § Verification methods`.

An earlier wording of that sentence ended *and the story that resolves it carries the `human-verified` label*, which was a **story's label mirrored in the corpus** and is forbidden without exception by `requirements-authoring § Corpus layout`. Raised by `@requirements-librarian` on 4 August 2026 and repaired the same day. The reading that saved it — that the skill states the same convention, so this was a cross-reference rather than a second home — is exactly why it survived three passes: it asserted the label of **one live issue**, which the board answers correctly and this page cannot. The repair points at the rule instead of copying the instance, which is what a cross-reference should have done from the start.

`—` in `Resolved-by` means no story has been allocated yet. It never means the link is unknown: the single home for requirement → story is the first table in `TRACEABILITY.md`, and this column is a view of it, regenerated in the same pass. A retired record's row is the one exception, and what this column then reads is fixed by the freeze rule in `README.md § How this folder works`.
