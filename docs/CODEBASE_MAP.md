# Codebase map

A directory-level map of what is on disk: what each directory and package is
for, and where the boundary between two of them lies.

**It states no model that has a home elsewhere.** The schema, the sync write
path, the ports, the refresh schedule and the API version are cited here and
repeated nowhere, per `docs/README.md § Conventions`. Which document answers
which question is `docs/README.md § The documents`, and is not restated either.

**Accurate as of 16 November 2026**, against the tree that lands the scheduled
zone sync, corridor resolution against the local copy, the review
session's ownership decisions, the zone feed (#232), the planning entry
point (#1), the planning gate on the local zone copy (#33), the car
routing adapter (#6), the access-marking tables and route check (#255), the
exclusion of marked ways from driving legs (#248), and the root's wiring of the
store and the tile set's identity to the planner (#249), the refusal of a
return to the origin with nowhere between (#5), the check that every
journey holds the mandatory waypoints entered (#3), and a journey
alternative's cost as the time it adds over the general route it is built
on (#7), its Turf value as what the zones it captures are worth (#9), the
loading of the areas the map data marks (#253), and the warned leg where
nothing avoids a marking between two locations the user entered (#271). It
is maintained by the work that changes the structure:
a PR that
adds a package, moves a responsibility, or adds a root directory updates this
file in the same diff, per `codebase-map § When code arrives`. A map drifted
from disk is worse than no map, because the reader who trusts it opens the
wrong file and has no way to discover that from the file they opened.

## Repository layout

`Architecture.md § D8` decides the shape: there is no module at the repository
root, and the Go service is one peer directory among several.

| Directory | What it holds |
|---|---|
| `docs/` | the documentation set, which is this repository's primary artifact |
| `service/` | the Go service — one module, `github.com/Caisesiume/TurfGPS/service` |
| `web/` | the client of `Architecture.md § D2` — a Vite + React build to static files |
| `migrations/` | the DDL for the PostgreSQL/PostGIS store of `Architecture.md § D4` |
| `scripts/` | local and CI checks, database verification, guarded reviews and merges |
| `.github/` | CI runs the project gates, PostGIS and Valhalla tests |
| `tools/knowledge/` | local SpannerCG and document lookup, described in `docs/TEAM.md` |
| `docs/archive/` | retired instructions outside discovery |
| `Makefile` | the gate recipes, which `scripts/team/gates.sh` runs directly where there is no `make` |

`bin/` appears on a machine that has built the service and is not in the
repository — `.gitignore` covers it.

## The Go module

Everything under `service/` is one module. `cmd/turfgps` is the executable and
the composition root: it reads configuration, opens a connection pool for each
background job configured, registers the routing adapter when a routing
engine is configured (#6) — planning through one of those pools, the sync's or
else the feed's, and none of its own (#249) — starts the HTTP
server, the sync worker and the zone
feed's poller (`cmd/turfgps/zonefeed.go`), and drains what is in flight on a
signal.
The server binds loopback unless `TURFGPS_LISTEN_ADDR` names another address
(#125). The same executable, run as `turfgps load-access-markings -extract FILE`
(`cmd/turfgps/accessload.go`), fills the access-marking tables from the extract
the tiles are built from and returns, so the clean host still needs one file
(`NFR-003`, #255). The planner the root builds reads the zone copy and the
access-marking tables through that pool, and the identity of the tiles the
engine serves from that engine's verbose status and the tile record
`TURFGPS_TILE_IDENTITY_FILE` names, as `DEPLOYMENT.md § The tile build` defines
(#249).

| Package | What it is for |
|---|---|
| `internal/config` | reads the runtime configuration from the process environment, the access-marking check's barrier tolerance (#255) and avoidance bound (#248) among it, neither with a default, and the tile record's path (#249) |
| `internal/corridor` | resolves the zones within a route corridor, through the corridor half of the `ZoneRepository` port it declares |
| `internal/httpapi` | the request surface — every HTTP handler is registered here or under here, behind the cross-origin grant to the origins `TURFGPS_CORS_ALLOWED_ORIGINS` names and to no other (#224); `POST /journeys` (`journeys.go`, #1) plans through `internal/planner`, in a wire shape that is provisional, answers 503 when no routing engine or no store is configured, or when no zone copy is held or it cannot be read, and 504 when a plan outlives the deadline the composition root sets below the server's write timeout (#6); a journey holding a warned leg is answered 200, each leg saying whether it is warned and a warned one naming its marked stretches as spans of its shape (#271) |
| `internal/planner` | plans a journey from an origin to a destination, through any intermediate destinations in the order entered (#2), via the `RoutingProvider` port it declares, never a concrete provider (#1); the port's contract is a route a car can drive (#6), returned as the OpenStreetMap ways it runs along, and every leg is checked against the `AccessMarkings` port it declares and refused where it crosses a marking in transit, while the markings and the `RoutingData` port report one extract (#255); the run at a location the user entered is read in `run.go`, and a refused leg is asked for again avoiding what it crossed, up to a configured bound (#248). Before each retry or warning search, the planner checks that the provider’s exclusions leave the required run open at each entered end. The planner retains entrance evidence across adjacent legs and warning searches. At a marked entrance, `AccessMarkings.Run` checks all source segments within the trace rounding bound. The planner requires a consistent node or a unique segment on the same way. Changing ways requires a shared node (#336). Where the provider then finds no route keeping off the places (`ErrNoRoute`) and both ends are locations the user entered, and the provider says it kept a route off no way but the ones the places were found on (`Exclusions`), the leg is produced warned instead, carrying no marking a connection avoids and naming every marked stretch on its shape, the run's included, in `warned.go` (`FR-129` to `FR-131`, #271) — never where an end is a stopping position the system chose, which `PlanLeg` is told directly until the stories choosing one land; it plans from whatever local zone copy is held and refuses only where none is, through the `ZoneCopy` port it declares (#33); it refuses a request whose destination is its origin unless it names an intermediate destination distinct from it (`FR-012`, #5); and every journey alternative leaves it through the check in `waypoints.go` that its mandatory-waypoint set is the set entered, none dropped and none substituted (`FR-004`, #3); every leg carries the provider's estimate of its driving time, from the answer that passed the check, and `cost.go` charges a journey alternative holding a Turf stop the time it adds over the general route it is built on, and one holding none — that route as it is — nothing, refusing one whose journey is not that route (`FR-008`, #7); the time added holds the time each stop carries as spent at it beside the driving, so a stop on the road already driven is not free, and a stop carrying none is refused (`FR-009`, #8) — what that time is, by access class, is priced before a stop reaches it, not there; and `value.go` derives an alternative's Turf value from the zones its stops capture, each once, and from nothing its route holds, taking what one zone is worth from its caller rather than stating a weight (`FR-007`, #9) |
| `internal/valhalla` | the Valhalla adapter behind `internal/planner`'s port, routing every leg for a car (#6), naming its ways through the engine's `trace_attributes` (#255), sending the places a leg is to avoid as `exclude_locations` (#248) and reporting the engine's no-path answer to them, error 442 alone, as the planner's `ErrNoRoute` (#271), and naming through `/locate` the ways it keeps a route off for each place, the planner's `Exclusions`, without which that answer is not believed (PR #297), reading each leg's estimated time from its `summary.time` (#7), and reading the identity of the tiles it serves as `internal/planner`'s `RoutingData` (`tileidentity.go`, #249); its integration tests run under the `valhalla` build tag against an engine CI builds from the OpenStreetMap extract in `testdata/`, which is ODbL-licensed data and not code — its README says so, and how to regenerate it |
| `internal/accessstore` | the PostGIS adapter behind `internal/planner`'s `AccessMarkings`: reads the current load's extract and calls the migration's route check (#255), and measures the run at a location the user entered against the least from the lengths `0004_access_run.sql` gives (`run.go`, #248); its integration tests run under the `valhalla` tag, against the engine and the tables loaded from the same extract |
| `internal/accessload` | the loader that fills the access-marking tables from an extract in one transaction and records the load (#255), the areas among them: the closed ways and the multipolygon and boundary relations that are areas and carry the keys, each one's linework taken whole or the load refused, and drawn by PostGIS as it enters `access_area` (#253); nothing the request surface imports reaches it |
| `internal/osmpbf` | reads an OpenStreetMap `.osm.pbf` file whole, its relations' members among it, or refuses it — the loader's reader (#255, #253) |
| `internal/ownership` | the review session's ownership decisions — whether the user holds a zone, whether they hold a region lordship anywhere, and a zone record's ownership fields carried as absent where the API omits them — through the two reads it declares as its ports, never the Turf adapter (#22, #23, #24) |
| `internal/turf` | the adapter for the Turf API, behind the `TurfClient` port of `Architecture.md § Ports and adapters`: `Client` for the sync's all-zones fetch, `SessionClient` for a review session's player-data and region requests, `FeedClient` for the zone feed (#232), all drawing on the process's one request budget |
| `internal/zonestore` | the read side of the synced zone store — the adapter behind `internal/corridor`'s port and `internal/planner`'s `ZoneCopy` (#33) — and where each connection pool is opened |
| `internal/zonesync` | the scheduled workers that write the local copy — the full refresh, and the zone feed's poller with its per-item ingest decision (`feed.go`, #232) — and the ports they declare |
| `internal/syncstore` | the PostGIS adapter behind those ports — the write side |

Four constraints across that set are not visible from the package names.

**Turf alternatives (#70, FR-060).** `Planner.Alternatives` in
`internal/planner/alternatives.go` builds on every checked general route.
`assembleRoutes` includes the quickest combination of checked legs if the
one-leg variations missed it. The caller supplies eligible, priced stops
on the existing drive in visit order. No selection leaves that road as a
plain alternative. Each alternative retains its own base, warnings and
mandatory locations. This is the construction step before budget and offer
checks. Automatic selection, detour routing and HTTP delivery remain separate.

**Routed detours (#103).** `Planner.DetourBases` in
`internal/planner/detour.go` retains each checked general route and
promotion. `DetourBase.ClassifyAccess` binds a result to that road.
`DetourCost` routes both parts of the chosen leg through the identified
stop and reports the change in driving time. The stop cost stays separate.
The snap gap check remains #256.

**Time assessments (#44, #51, #71, #72).** In `internal/planner/budget.go`,
`Planner.AssessAlternatives` compares the complete set of checked alternatives
before curation. It uses the entered limit and a documented deployment
multiplier. The comparison retains road and Turf costs separately. Missing
bounds or an unrepresentable cost prevent assessment. The model lives in
`CalculationSpecification.md` under *Additional journey time* and *The absolute
additional-time ceiling*.

**Recommendation ceiling (#50, FR-045).** `Planner.Recommend` in
`internal/planner/recommend.go` takes the checked assessments as a set.
Only alternatives within the absolute ceiling reach zone valuation and
curation. The fastest road remains the reference throughout. Nothing
surviving the ceiling check means an empty offer. HTTP currently serves
the ordinary journey only.

**Access classification (#77, #78, #79, #83, #98–100).**
`Promotion.ClassifyAccess` in `internal/planner/classification.go`
uses caller-supplied feature and exclusion checks. `validation.go`
selects direct or walking checks at the established stop. The provider
supplies the identified connection, applicable checks and terrain evidence.
`terrain.go` orders the deployment's labels. Weak evidence retains a
confidence level without a price. `directtolerance.go` reads an explicit
distance and origin. Its embedded policy bound is extracted from
*Direct-access tolerance* in the calculation specification and checked
against that section by a test. Startup binds the direct tolerance to each promoted road (#84).

**Access disclosure (#102).** `RecommendationView` in
`internal/planner/presentation.go` attaches caller-supplied notices to
specific surviving stops. An uncertain reserve is still unpriced. The
presentation layer grants no eligibility.

**Replacement and reserve access (#276).** Live classification checks the
car position before uncertain terrain or walking evidence can end evaluation.
`internal/planner/reviewpresentation.go` retains independent candidates on
the server for the selected road. `reviewoffer.go` checks the exact visit,
car position, site and map publication. `reviewterms.go` and `zonereview.go`
support unwarned roads with independently priced stops and checked shared
walks. The live evaluator in `sharedprice.go` can group walks at the same
car visit when each shorter walk is an exact prefix of the longer one and
sharing saves time. `reviewprefix.go` rechecks each member and reprices the
surviving walk before the replacement or reserve budget is assessed.
Rejection preserves
other visits, accumulates exclusions and rechecks access, the time ceiling
and notices before returning the route. Undo restores one prior selection
and its exclusions. Uncertain reserves remain unpriced and unscored. Driver placement stays separate.

`ZoneReview.CheckReserve` tests a possible swap against the selected
revision. It requires the exact stop and visit, matching traversal evidence
and publication, fresh access checks and room under the absolute ceiling
for the configured upper bound (`config.LoadReserveBound`). The bound never
enters scoring. After rejection exhausts priced replacements, clients can
add `application/vnd.turfgps.reserve+json` to the review request's existing
`Accept` list. `ZoneReview.ReserveProposal` calls `RecheckReserve` before
returning a reviewed borderline coordinate and its checked stop. The optional
`review.reserve` carries the map zone, uncertainty flags and incremental
`upperBoundSeconds`. It leaves the selection and time unchanged. Undo clears
the proposal. Only an opted-in review can send `action: "accept"` with the exact zone ID
disclosed for that token and revision. `acceptreserve.go` rechecks the proposal
and every retained reserve, including on later edits and Undo. After pricing
the remaining visits it merges the unpriced stops in road order. Each carries
a `reserve` disclosure. While any remain, `additionalTimeRangeSeconds` replaces
the scalar with the priced subtotal and the cumulative conservative upper
bound. Undo of approval restores the post-rejection route without a proposal.

**Candidate promotion (#74, #75).** `Planner.Promote` in
`internal/planner/promotion.go` takes each route's deduplicated corridor set
from `Planner.Corridors`. A caller supplies the selection rule for sets that
exceed the configured cap. Only selected zones proceed to full evaluation.
`Promotion.CapBound` records which alternatives lost candidates to the cap.

**Candidate limit disclosure (#76).** `Planner.PresentRecommendations`
in `internal/planner/presentation.go` evaluates one promotion batch and
uses the same budget and curation as `Recommend`. The view receives its
own figure-free notice once if any road was limited, including a road
later removed from the offers. Presentation copy and rendering belong to
the caller. The ordinary journey endpoint does not serve recommendations.

**Manoeuvre pricing (#393).** `planner.ProposedStopTimings` reads the
release's uncalibrated estimates from `CalculationSpecification.md`.
Classification passes the checked road at the final stopping position.
Walking adds explicit car actions and gets its round trip separately
from the validated walking profile. The sample uses synthetic car actions.

**Parking area notices (#278, FR-141, RD-108).** In `accessload/read.go`,
`Area.parkingRestricted` requires the feature's own `amenity=parking` and
its own restriction. Site membership cannot set it. `Area.parkingWKT` holds
raw `MULTIPOLYGON` WKT without an SRID, or an empty string when unavailable.
`write.go` stages both and publishes them with `public.access_area` (0015).
The separately GiST-indexed `parking_outline` geography preserves holes.
`accessstore.Store.RestrictedParking` uses `ST_Covers` on that outline,
including the boundary. Any match wins. Otherwise the filled `geom` can
only flag an unknown result for a marked legacy row or a restricted area
without an outline. Access markings, route exclusions and automatic stop
eligibility stay unchanged.

`httpapi/stoppingnotice.go` accepts same-origin or allowed CORS
`POST /stopping-notice` requests with exactly two JSON numbers, for example
`{"latitude":57.7,"longitude":11.9}`. `planner.Planner.StoppingNotice` checks
the optional provider and verifies the publication before and after the
lookup. A verified result returns only `{"uncertain":true}` or
`{"uncertain":false}`. Unverified lookups return non-2xx. The handler
neither routes nor logs points or returns map features. In `web/src`,
`useStopEditor.tsx` combines `api.ts`'s result with existing stop warnings.

**Stopping road evidence (#395, #397).** `planner.StoppingRoadFromWay`
checks class and speed from the same resolved driving way with all its
tags. Manoeuvre context and drivability need separate evidence.
See [OSM speed syntax](https://wiki.openstreetmap.org/wiki/Key:maxspeed)
and `TestOSMSpeedExtract` for the committed Göteborg sample.
`accessload.LoadFile` stages the tags during the third read and
`accessstore.Store.StoppingWay` retrieves them by publication and way
(#399). `DetourBase.ClassifyAccess` binds that store to its checked
publication and reuses way evidence only within one evaluation (#401).
The provider supplies manoeuvre evidence per stopping position. The
live recommendation session remains unwired.

**Service road discovery (#403, #405).** The HTTP sample uses
`AccessChecks.WithRouteServiceStops` with synthetic map and validator
evidence. For each promoted zone the planner checks route vertices inside
that leg's corridor. It selects the first eligible direct-range vertex or
the first walking candidate, then validates only that choice. A changed
point or way fails correlation. Visits follow the chosen anchors in
driving order and retain the stopping uncertainty notice.

**Ground evidence (#407).** Discovery uses `CheckGround` for direct-range
stops. The provider must examine the resolved driving way and link from
stop to zone on the requested publication. `ground.go` checks the returned
identity, surface coverage, structures, terrain and barriers before applying
the normal validation and pricing checks. Positive separation triggers
walking validation. Unresolved levels stay unpriced. The sample supplies
synthetic evidence. A live geographic provider is still required.

**Surface candidates (#411).** `planner.GroundWay` and
`planner.GroundRelation` select closed ways and explicit multipolygons
with `area:highway=service` or both `amenity=parking` and `parking=surface`.
Use the full tags from the checked publication and retain the relation
reader's conflict flag. A last-value map loses duplicate-key conflicts.
The selector withholds unrecognised tags, including negations, and
accepts only a conservative subset of metadata. This can reduce coverage.
The provider supplies the complete referenced geometry and checks for
conflicting features.
When `NeedsDetail()` is true, supply `ParkingDetail` from independent,
finer mapping for the same site and feature. Selection proves none of
these facts.

**Ground coverage (#413).** `planner.GroundGeometry` checks the selected
feature, publication, member roles and ordered references. The full local
longitude/latitude segment must stay strictly inside a valid polygon and
clear of every ring. Coincident endpoints use a point. A separation
within one floating-point step at the full longitude span is treated
as ambiguous, including a vertex nearly touching a non-adjacent edge
in the same ring. The planner checks holes as filled polygons for overlap
or contact, independently of vertex order. The planner uses
the pinned pure Go `simplefeatures/geom` package for polygon validation
and intersection. It withholds ambiguous shapes, including dateline
crossings, multiple exteriors, split rings and tagged relation members.
`TestGroundLinkGoteborg` exercises a mapped lot in the committed extract.

**Walking geometry (#415).** `valhalla.Client.PedestrianPath` requests
one pedestrian leg and traces that same walk to ordered way IDs using
pedestrian costing. The requested points remain separate from the actual
edge endpoints. Retrieve each direction independently. The planner still
needs access, connectivity, endpoint and terrain evidence before pricing
a walk. CI checks both directions on Kungsgatan using the pinned tiles.

On Brunnsparksbron the engine can end a pedestrian way trace one
segment early. Keep the original way IDs only when the indexed trace
covers the exact routed prefix through the penultimate point. Under the
same deadline, one additional `edge_walk` request checks the final directed
pair of routed points. It must identify one way, including any repeated endpoints.
Neither trace fills a gap between a routed endpoint and a requested point.
If only the last vertex diverges on a walk of at least four points,
use that answer only to veto conflicting way IDs on shared directed
movements, regardless of edge grouping. Ignore the divergent last span.
Under the original deadline, trace the encoded prefix through the third-last
vertex without a cutoff. If the prefix lacks only its last vertex, use
the same final-pair check described above. A reply such as `[A,B,B]`
must prove movement from A to B and name the same way on both spans.
Keep only the routed pair. Trace the last three vertices separately with
tight endpoint cutoffs. The fresh prefix and suffix must cover the exact
routed vertices, sharing only the join vertex. Each retained edge must
contain movement, though vertices may repeat.
No further retries are allowed. Car matching is unchanged.

**Pedestrian way checks (#417).** `planner.PedestrianPath.CheckWays`
requests each distinct way once per direction on the same publication.
It returns FR-075 evidence in trace order, including repeated ways.
RD-103 uses the RD-063 permission values for explicit `foot` tags.
The classifier withholds unknown values, unresolved qualifiers and
missing records. `usableWays` rejects a path with any such gap. A passing
way check alone cannot establish or price a visit.
`accessstore.Store.PedestrianWays` (#419) reads these tags from the
current publication. The loader and planner share `osmpbf.PedestrianTag`.
See `TestStoppingPublication` for the file load, lookup and rollback tests.

**Walking surfaces (#435).** `osmpbf.WalkingSurfaceTag` retains raw
surface keys in the same pedestrian batch. `PedestrianWay.PlainSurfaceTag`
reports a single unqualified tag per visit, including the return. Missing,
compound and qualified evidence stays unresolved. See
`TestPedestrianWaysGoteborg` and `TestWalkingSurfaceObservations`.

**Round trips (#421).** `AccessChecks.WithPedestrianRoutes` selects the
detour base's own engine, store and publication. `planner.TraceWalk`
requests each direction separately, retains the actual edges and checks
ways in visit order. The pinned Kungsgatan test exercises Valhalla and
PostGIS together. A gap at either end or a restriction on either path
rules the walk out. Way evidence alone leaves the walk unpriced.

**Routed walking profiles (#423).** `AccessChecks.WithWalkTerrain`
enables routed walks with a provider for the exact site and publication.
Only mapped out-and-backs with matching reversed ways and vertices can
use the existing single-zone time model. The provider must verify access
in both directions and supply continuous terrain and surface evidence.
`accessstore.Store.WalkingDistances` measures each adjacent pair in one
ordered PostGIS query. Only a complete ordered profile supports timing.
A known steep section can exclude even a partial profile. The production
terrain provider, profile construction and speed adjustment remain open.

**Elevation observations (#427).** `elevation.Reader.Read` groups visits
by raster block and pixel on one manifest, then replays input order.
The [D6 measurements](guides/elevation.md) explain the tradeoffs. Check
for a nil height before using a sample. The reader does not establish
ground, surface material, barriers, pedestrian access or a complete
profile. The service does not yet activate a terrain provider.

**Offline elevation import (#429).** `turfgps load-elevation` runs
`elevation.Load` on a dedicated local builder. See the manifest format
and prerequisites in [DEPLOYMENT](DEPLOYMENT.md). `TestOfflineElevation`
uses disposable PostGIS to exercise adjoining latitudes, checksum failure
after a previous tile, wrong location and publication isolation.

**Walking grades (#431).** `elevation.Reader.ObserveWalk` binds raw
surface observations to routed spans. `planner.checkWalkProfile` accepts
only independent `GroundGrade` records for the matching map load and
directed stretch. See RD-104 and `TestRoutedWalkProfile`.

**Ground surveys (#433).** `elevation.OpenSurvey` reads a small pinned
[field survey](guides/elevation.md#independent-ground-surveys).
`Survey.CheckWalkTerrain` provides grades only. It leaves access and
terrain clearance unresolved. See `TestSurveyGrades`.

**Walking clearance (#439).** `elevation.NewTerrain` combines the optional
ground survey with independent field or map checks for a site and exact
two-way route. The trusted caller supplies the source for each traversal,
including surrounding features and all intervening gates and access areas.
The adapter checks the recorded identities, ordering and completeness.
An unresolved direction cannot grant clearance. A verified barrier or
level separation in either direction survives missing grades. Continuous
surface evidence must agree on every visit. See `TestTerrainClearance`
and `TestClearanceRepeatAndReturnOnly`. There is no live clearance feed
connected yet.

**Mapped walking approaches (#441).** `AccessChecks.WithMappedApproaches`
uses one provider for missing endpoints and terrain. `elevation.Terrain`
can supply the independently recorded path from the stop to the zone and
back. Both engine traces must retrace exactly. The routed section must
occur exactly once in one matching record. The full walk must pass the
way checks again in both directions. The added spans count toward the
walking profile, distance, gradient limit and time. No snapping tolerance
or straight-line estimate fills a gap. Unmapped approaches remain a
separate low-confidence case. See `TestMappedApproaches`.

**Recommendation reports (#387, #461).** `POST /recommendations` accepts
the journey fields and a complete [attribute_order](guides/ranking.md).
The live service requires this order. Optional nonnegative `max_walk_metres`,
`max_gain_metres` and `max_gradient` (absolute rise over run) apply to this
request only. Zero is a limit. Omitting a limit leaves it unset.
With a deadline and a request-scoped
`httpapi.WithRecommendations` provider, the handler calls
`Planner.PresentRankedRecommendations` and returns a stop report.
The session binds the player's complete attribute order to the server's
weight curve and its documented origin (#391). A per-search reader observes
zone types before the union across legs. Only promoted, admitted captures
inside the ceiling reach scoring. An absent type identifies an ordinary zone.
A scored ID with missing or conflicting records, or an unsupported type,
fails the search.
It refuses a warned route because the report cannot convey the marked
geometry and confirmation step. `cmd/turfgps/live.go` binds reviewed stops,
calibrated walking and timing inputs, and the player's ranking.
Without that configuration the endpoint returns 503.
The service constructor in `cmd/turfgps/terrain.go` validates optional
[terrain file pins](DEPLOYMENT.md) before listening. When a report provider
is present, `Planner.PinPublication` binds its request to the same map
publication as the cached walking evidence. Every routing check still verifies
the current load and engine. A new load ID requires fresh evidence even when
the extract digest matches.
The synthetic HTTP example exists only in the planner test binary.
From `service/`, run
`go test ./internal/planner -run '^TestRecommendationHTTP$' -v -count=1 -timeout 0 -args -serve-sample`
for a foreground sample at `127.0.0.1:8080`. Stop it with Ctrl+C.
Only the fixture from (57, 11) to (57, 11.1) is accepted. All zones,
roads and access evidence are synthetic. No external services are used.

### Zone review (#276)

`web/src/api.ts` opts in on `POST /recommendations` by explicitly listing
both `application/vnd.turfgps.route+json` and `application/vnd.turfgps.review+json`
in `Accept`. The optional `review` object supplies a token, revision and a
`routes` array of editability flags in report order.
Without a session or for a noneditable route, the report remains read-only.

**Private visits (#276 AC14, RD-109).** The live form requests
`application/vnd.turfgps.private-visits+json` for one read-only route
and additionally opts into `application/vnd.turfgps.private-review+json`
for a verified editing session. Both require
`RecommendationSession.PrivateVisits`. Production leaves it disabled.
The usual refusal for an unproved warning is HTTP 422.

`planner.PresentedAlternative.PrivateVisits` checks the unchanged ordinary
drive, classified visit, driving way and interior vertex. A private visit
must sit strictly inside a proved marked way. An unaffected visit needs
a separately checked leg without marks. Each grouped visit binds every
capture to its original priced group in order. Ambiguous visits and
detours remain withheld.
`httpapi/privatevisits.go` preserves all marks in leg order. The visit
references use zero-based leg, vertex and mark indices. A proved clean
visit has an explicit `null` mark. Groups include `additionalZones` in
capture order and share a single stop notice. OSM IDs travel as
decimal strings. The client checks the response type and visit bindings
before showing the stripes, stop notices and single route confirmation.
The confirmed view stays in memory. The Go handler and live browser tests
share the sample response in `web/src/testdata/private-visits.json`.

`planner.NewPrivateZoneReview` supports individual and shared visits on
the same warned drive. Editing a shared visit requires negotiated walk
distances. Each zone has its own action. Surviving members retain their
order and checked walk prefixes. Replacements need a separate visit.
The handler and browser replay `web/src/testdata/private-group.json`.
Rejection, a priced replacement and one-step Undo recheck
the selection, access evidence and time ceiling. Each edited
response must retain the private review media type, route geometry,
warnings and exact proof for every unchanged visit. Removing the last
suggestion leaves the route warning and Undo available. Confirmation
resets on a changed revision. Before confirming an editable private
route, the browser sends `verify` to the review endpoint. The service
rechecks the current selection and revision without extending the idle
period. An expired or unverifiable review requires a new plan.
The HTTP handler and browser replay share
the four responses in `web/src/testdata/private-review.json`.

**Optional reserve on a warned drive.** `NewPrivateZoneReviewWithBound`
can offer one unpriced reserve when no timed replacement fits. It needs
a configured bound, fresh zone data, a reviewed borderline coordinate
and proof of a separate, unique visit on the unchanged drive.
`privatereserve.go` checks the target, map publication, car and walking
evidence again before the visit can enter a report. A missing proof or
an exceeded ceiling withholds the reserve. An unbound review still
supports priced edits.

The browser negotiates walk distances and reserve support on rejection.
The response keeps the private review media type. A proposal carries
`review.reserve.privateVisit` and remains outside the plan. Repeated
coordinates use the verified leg, vertex and marking. The proposal's
`requiresWalk` flag must match its paired paths. Unpriced walks have
no numeric distance fields. Skip leaves
the current revision unchanged. Acceptance uses the disclosed zone and
revision, keeps the stop unpriced and widens the displayed time range.
Undo after acceptance removes the reserve. An affected visit keeps its
road notice through confirmation. The shared Go and browser fixture
is `web/src/testdata/private-reserve.json`. The walking case uses
`web/src/testdata/private-walk-reserve.json`.

`service/cmd/turfgps/terrain.go` supplies the default 30-minute idle period
or a positive `TURFGPS_REVIEW_IDLE_TIMEOUT` override. The in-memory store
starts the period at creation and renews it only on successful edits,
including undo. A service restart loses unconfirmed reviews.

`web/src/zoneReview.ts` posts JSON to `/recommendations/review` with the same
`Accept`, the current `token` and `revision`, zero-based `route`, and either
`action: "reject"` with a `zone` ID or `action: "undo"` without `zone`.
`internal/httpapi/review.go` and `reviewstore.go` return only the selected
route (now index 0), increment the revision and report `removed`, `suggested`
(zero if absent) and `canUndo`. Replan on conflict (409) or expiry (410).

**Live browser.** The real journey form sends manually entered endpoints,
additional time, attribute order and optional walking limits only on submit.
Use the configured API origin. Editing clears the report and cancels pending
work. Mapped reports include the drive line and zone markers.

**Selected zone details (#276, #532).** The browser adds
`application/vnd.turfgps.zone-facts+json` to `Accept` throughout review.
The session keeps this choice through edits, Undo and private verification.
Each eligible mapped zone can carry `facts` with takeover points, points
per hour and an optional type ID from the planning snapshot. A zero score
is valid. The existing staleness notice still applies. Files, proposed
reserves and accepted reserves supply no facts to the display.

`service/internal/planner/zonefacts.go` prices each capture on the
selected drive. For a single capture the cost is the stop time. For a
checked shared walk it is the time saved by removing that capture,
repricing the surviving walk when either endpoint changes. These amounts
need not add up to the route total. The API omits `additionalTimeSeconds`
when the planner lacks a price. `web/src/RecommendedRoute.tsx` shows
the selected zone's details beside its name during review.

To check a private shared walk, replay `web/src/testdata/private-group-facts.json`
as in `LiveJourney.replay.test.tsx`. Removing MiddlePark changes FarPark
from 36 to 48 seconds. Keep prices for unrelated visits unchanged. At
320 × 480 with normal and 125% text, keep the zones, open the confirmation
prompt, tab to confirm and return to review. Check that the selected
zone's details and the warning at confirmation clear the action buttons,
and that returning to review brings the warning and estimate back into view.

**Local browser comparison (#389).** With the sample running, leave
`VITE_API_BASE_URL` unset and run
`npm --prefix web run dev -- --host 127.0.0.1 --port 5173 --strictPort`
from the repository root. Open `http://127.0.0.1:5173/`. Try 9 minutes
and select the stretch, then try 30 minutes on the same journey.
The separate sample form calls the API directly and uses only the fixed
fixture locations. Production builds omit the sample. Stop each process
with Ctrl+C. Local report files are never sent to the service.

**General road routes (#68, FR-058).** `internal/planner.GeneralRoutes`
uses the optional `RouteOptions` port for each consecutive pair of entered
locations. Repeated directed pairs share checked choices and warning
evidence within a request. `internal/valhalla` requests an alternate
and verifies the directed segments of each trace against its trip.
`general.go` retains public branch exclusions when a detour still uses
an unproven private approach. The configured `AvoidUpTo` bounds retries
per midpoint search and the number of additional warned paths explored
per leg. Two clean paths end discovery. Only ordinary checked avoidance
can justify a warning. A marking on an admitted approach must also be
required by the entrance evidence. Unproven warnings can guide probes
but never enter a journey, even when no alternative remains
([Owner decision](https://github.com/Caisesiume/TurfGPS/pull/335#issuecomment-8033650841)).
Across legs,
native alternatives and retries, the planner checks reported exclusions
against protected access ways and verifies the mapped entrance at each end. The planner compares directed stretches of OSM
ways after access checks. The `PathComparison` port uses PostGIS in
`internal/accessstore` to distinguish bends from different samplings
or snaps along the same straight end segments.
`Plan` and `POST /journeys` keep their single-route contract.

**`internal/config` deliberately has no default for the refresh schedule or the
all-zones endpoint** — the monthly instant's time of day and time zone (#233),
and the endpoint. They arrive from the environment or the sync does not run, so
that this module is a second home for none of them; their home is
`Architecture.md § Retrieving zones`. `internal/turf` writes no API path for
the same reason, and takes the endpoint as a resolved URL. The zone feed's
interval and endpoint are held the same way, in a configuration block of their
own (`internal/config/zonefeed.go`), with the same home.

**`internal/zonesync` exports no way to run a single refresh.** The only
exported entries that can reach an endpoint are the two loops — the
scheduler's and the zone feed's — which the process owns for its whole life,
so there is nothing for a handler to call.

**No package may reach `internal/zonesync` transitively except the composition
root and `internal/syncstore`**, which is exempt because it implements the
ports the worker declares and must name them. Nothing reachable from the
request surface imports either. That is checked rather than intended, by a test
that refuses rather than passes when the packages it names are missing —
`service/internal/zonesync/offrequestpath_test.go`, which is also where the
argument for guarding this structurally lives.

## The client

`web/` builds to static files, deployed on Vercel and calling the service
cross-origin, per `docs/adr/ADR-0006-deployment-topology.md`. `src/api.ts` is
the one call path to the service; `src/apiBaseUrl.ts` validates the service's
address, which `vite.config.ts` fixes into the bundle at build time.
`test/nfr-005-static-serving.test.ts` serves the built output from a plain
file server and is `NFR-005`'s acceptance test.

## Why the zone store is two packages

This is the boundary most easily mistaken for a filing convention, so it is
stated here rather than left to be inferred from the names.

The split is what keeps the import-graph invariant above checkable: one store
package holding both halves would put the sync worker in the transitive imports
of every handler that ever reads a zone. The argument in full is on
`service/internal/zonestore/zonestore.go`'s package doc, beside the code it
constrains, and this file does not repeat it.

The boundary itself: `internal/zonestore` answers questions — it opens the pool,
reports how current the local copy is and whether one is held at all, and
resolves a corridor's zones from it —
and a handler may import it. Neither it nor `internal/corridor` may reach
`internal/turf` or `net/http`, which `service/internal/corridor/noturf_test.go`
checks.
`internal/syncstore` writes, imports `internal/zonesync` for its port
types, and no handler could usefully import it.

**A pool is opened per background job, and the package that opens them does not
hold them.** The sync and the zone feed each get one, so neither job's wiring
depends on the other's being configured. `internal/zonestore` carries the
constructor that opens each and pins the settings the service holds it to; the
composition root holds the only references, and closes each on every path but
one. Which settings, and why each is pinned, is on those constants in
`service/internal/zonestore/zonestore.go` and is not repeated here.

**The exception is the stop-timeout branch**, where `service/cmd/turfgps/main.go`
returns without closing — deliberately, to avoid blocking on the one connection
that has not come back, and `zonefeed.go`'s supervision of the feed does the
same. It is not a leak to be tidied up; the reason in full is
on that branch, and what it leaves behind for an operator reading `sync_run` is
`Architecture.md § The sync write path`.

**One of those pools reaches the read half too.** The root hands each to
`internal/syncstore`, and the sync's — or, where no sync is configured, the
feed's — to the planner as well, which reads `Reader.Snapshot` and
`internal/accessstore` through it (#249); the request path opens no pool of its
own. In one statement the snapshot reads zone presence, the database clock and
the latest successful feed and full refresh (#35). Only presence gates planning.
`Journey.ZoneDataStale` reaches `POST /journeys` as `zone_data_stale`, true if
either success is missing or older than its bound, false otherwise. With a
routing engine and store configured, the planner requires positive Go durations
`TURFGPS_ZONE_FEED_MAX_AGE` and `TURFGPS_ZONE_FULL_SYNC_MAX_AGE` from
`Architecture.md § Retrieving zones` (`internal/config/zonebounds.go`).

`Reader.ZonesInCorridor` and `corridor.Resolve` still have **no callers**
outside their tests, and `internal/httpapi` imports neither store: the planner
reaches them through the ports it declares.

## The database directory

`migrations/` is a root peer and not a subdirectory of `service/`. Why it sits
there rather than inside the module is the opening of `migrations/README.md`,
which is the directory's front door and carries the rest of what a reader
needs: the file convention, `migrations/README.md § Applying one`, the ingest
field mapping the sync writes against, what the worker owes the run record,
the feed cursor and refusals (`0002_zone_feed.sql`), the last successful poll
(`0006_zone_feed_success.sql`, #35), the access-marking tables
and route check (`0003_access_markings.sql`, #255), and the statements the run
at a location the user entered is measured by (`0004_access_run.sql`, #248).

The schema and the write path themselves are `Architecture.md § The schema` and
`Architecture.md § The sync write path`. Neither this file nor
`migrations/README.md` repeats them.

## Keeping this file true

Two properties are worth checking whenever this file is edited, because both
have failed elsewhere in this repository.

- **A directory or package listed here exists on disk.** This map describes
  what is, never what is planned; a planned package belongs on the board.
- **A description here does not restate a model.** Where a package's behaviour
  is decided by a document, this file names the document and stops. The
  reasoning is `docs/README.md § Conventions`.
