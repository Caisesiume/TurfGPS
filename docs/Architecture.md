# Architecture

How TurfGPS will feasibly satisfy the behaviour defined in `SPECIFICATION.md`.

This document owns *how the system is built*, and the properties of the data it is built on. It does not restate what the system does, and it does not restate a formula or model — those are stated once, in `CalculationSpecification.md`, and copying one breaks the anti-duplication rule the documentation depends on.

Where a section of another document is referenced, the document is named. An unqualified italic name refers to a section of this one.

**Status: technology decisions recorded, structure incomplete.** The decisions in *Technology decisions* were taken on 31 July 2026 and are binding until revised. The content this document owed from `Concept.md` was moved in on the same date. What it still owes independently is listed under *Still owed by this document*.

---

## System context

TurfGPS is a single-tenant, account-free web application over a self-hosted geospatial data plane.

It consumes exactly one third-party service at runtime — the **Turf API** (`https://api.turfgame.com/v7`), for zone data, player rank, held zones, and region lordship. Everything else it needs is derived from open datasets it hosts itself: road and path geometry, elevation, and map tiles.

It integrates outward with **Google Maps** for stop-by-stop hand-off, per *The waypoint limit problem* in `SPECIFICATION.md`. It provides no navigation of its own.

---

## Response time and progressive results

The pipeline is compute-heavy. A long journey generates several route alternatives, each with a corridor containing many candidate zones, each requiring routing and access analysis.

This system is used in a **planning session**, not while driving. Players hunting a particular attribute sit down deliberately and plan at length to collect as much as they can. That user is willing to wait for a thorough answer, so **thoroughness should be preferred over speed** in the initial solve. The latency budget is generous — tens of seconds is acceptable where it buys better coverage.

Progressive results remain valuable, but as reassurance rather than as a hard deadline: a first usable answer, such as the baseline route with its directly road-accessible zones, gives the user something to look at while the rest continues. The interface must show that analysis is still in progress and what remains outstanding.

The strict latency requirement lies elsewhere. **Zone replacement during route review must feel immediate**, because that is an interactive loop the user drives one decision at a time — see *Consequences for the optimizer* in `SPECIFICATION.md`. A design that returns only a complete result set, or that cannot re-solve quickly from retained state, fails this requirement, and the difference is architectural in both cases.

---

## Technology decisions

Each decision below records what was chosen, why, and what it costs. A decision marked **Proposed** follows the repository convention in `docs/README.md`: it is a concrete position to argue against, not a measured result.

### D1 — Go for the backend pipeline

**Decided.** The optimizer, access analysis, solve-session server, and zone-sync worker are written in Go.

The determining requirement is not raw compute but **retained state**. *Consequences for the optimizer* in `SPECIFICATION.md` requires the candidate set, access classifications, and computed costs to survive the initial solve, and *Response time and progressive results* above requires re-solve to feel immediate by reusing that state rather than recomputing it. That is a long-lived stateful process, and it rules out any serverless deployment target regardless of language.

Given that shape, Go earns its place on three properties: a natural fit for a stateful service holding many concurrent solve sessions; bounded worker pools with `context` cancellation over the candidate fan-out, which is directly how progressive results gets implemented rather than simulated; and a single static binary, which keeps deployment simple as `DEPLOYMENT.md` will require.

**What it costs.** Go has the thinnest geospatial ecosystem of the candidates considered. The mitigation is deliberate and load-bearing: **push geometry into PostGIS** — corridor buffers, proximity filtering, and the nearest-neighbour query behind *The activity baseline* in `CalculationSpecification.md` are all SQL — and keep in-process geometry to the light work that `orb` covers. Raster sampling is the one area where Go is genuinely weaker, and it is addressed in D6.

Python was recommended and not chosen. The reasoning above is why the choice is defensible rather than merely accepted.

### D2 — Vite + React SPA for the frontend

**Decided.** The client is a static single-page application built with Vite and React, served as files, talking to the Go service over HTTP.

The product has no SEO surface and no server-rendering benefit: it is an authenticated-by-nothing, map-heavy, interactive planning tool. Server-side rendering would add a build and deployment layer serving no requirement.

It also removes a hazard. A framework whose default deployment target is serverless creates continuous pressure toward a topology that D1 has already established cannot work.

The zone-by-zone review under *Reviewing zones one at a time* in `DESIGN.md` is a map-and-single-card interaction and must be built mobile-first, per *Platform and mobile-first design* in `SPECIFICATION.md`. A wide table is a specification violation, not a styling choice.

### D3 — Valhalla as the default routing engine; openrouteservice as a registered adapter

**Decided.** Valhalla serves both car and pedestrian routing. openrouteservice is implemented behind the same port as a selectable alternative.

Valhalla is the default for four reasons that map directly onto stated requirements:

* **One instance serves both costing models.** Car and pedestrian routing come from the same tiles, where OSRM requires a separate process and graph per profile.
* **Grade-aware pedestrian costing is native**, not an add-on. *Accessibility scope for the first release* in `SPECIFICATION.md` ships elevation-aware walking in full, so this is a first-release requirement.
* **`sources_to_targets` batches the matrix**, which is the mechanism by which the call budget is satisfied — see *The call budget* below.
* **`locate` returns edge attributes** — road class, speed limit, drivability, `layer` — which is exactly what *Enforceable exclusions* in `SPECIFICATION.md` must test against when validating a stopping position.

**Why not split engines by need.** Using one engine for car routing and another for walking was considered and rejected. The stop model in *Elevation-aware walking time* in `CalculationSpecification.md` chains car → walk → car through a single stopping point. Two engines snap that point to their own graphs, so the two halves of one stop's cost would be computed against **different geometry** — and the failure is silent, because every stop still yields a plausible number. Against a product whose measure of success is that *no zone is classified confidently and wrongly*, a silent geometry mismatch is the worst available failure mode. One engine owns any geometry that must agree with itself.

**On openrouteservice specifically.** Its hosted free tier is not viable here and must not be treated as a fallback. Published quotas are on the order of thousands of directions and hundreds of matrix requests per day; the candidate counts in *Bounding the candidate set* in `CalculationSpecification.md` mean a single journey can exhaust a day's allowance. This is precisely the failure *The call budget* exists to prevent. Self-hosted openrouteservice is a legitimate alternative and is why the adapter exists; the hosted free tier is not.

The adapter seam makes this decision **measurable rather than permanent**. Once real corridors exist, both engines can be benchmarked on the same journeys and the default revisited on evidence.

### D4 — PostgreSQL with PostGIS as the single stateful store

**Decided.** One database holds synced zones, the OSM-derived feature data, and stored plans.

Zones need a spatial index for corridor resolution. The OSM data needs the attributes routing engines do not expose — barriers, `layer`/`bridge`/`tunnel` relationships, parking areas, access restrictions, `maxspeed`. Plans need ordinary transactional storage keyed by a short code. These are one problem, and splitting them across engines would mean joining across process boundaries for queries that are naturally a single statement.

This also replaces the MongoDB of the removed prototype. That store was never reachable from the design: it indexed zone coordinates as `[latitude, longitude]` under a `2dsphere` index, which GeoJSON specifies as `[longitude, latitude]`, so every spatial query it could have served would have been wrong.

### D5 — Primary-markets data extract for the first release

**Decided.** The first release builds its data plane from an OSM extract covering **Sweden, the United Kingdom, Germany, Norway, Denmark, and Finland** — the markets named in *Geographic scope* in `SPECIFICATION.md`.

The point that makes this safe: **this is a data decision, not an architectural one.** The same stack runs on a six-country extract or on the planet. Widening is a longer import against unchanged code, not a rewrite.

It does **not** answer the question of self-hosting versus metered APIs at global scope, set out under *The cost consequence*. It defers the cost commitment while keeping the architecture that makes either answer reachable. The question stays open and stays owned by this document.

### D6 — Elevation sampled from Copernicus GLO-30 — *Proposed*

The [Göteborg comparison](guides/elevation.md) measured both options and a prepared raw file. The first adapter (#427) uses grouped PostGIS raster. Its observations cannot by themselves establish a usable walk. The raster release is independent of the OSM extract. A manifest digest pins the source files. A GiST index on the convex hull finds candidate blocks for each visit and the reader withholds ambiguous pixels. Sampling a route for terrain and enabling the provider remain separate decisions.

Global 30-metre elevation as the baseline everywhere, with national high-resolution models added later as adapters under *Global data first, local data as enhancement*.

Two distinct consumers must not be conflated:

* **Walking speed by gradient** may influence the engine's choice of path. The planner prices the verified walking profile separately. Engine times and surface rasters cannot establish a ground grade (RD-104). The [field survey adapter](guides/elevation.md#independent-ground-surveys) binds each measurement to a directed stretch and map publication. It can supply evidence for a steep section even when coverage is incomplete. Pricing also requires the remaining terrain and access checks.
* **Barrier and feasibility detection** under *Elevation and feasibility rules* in `SPECIFICATION.md` — cliffs, embankments, retaining walls — requires sampling the raster directly along the candidate access path. A routing engine that has already declined to route somewhere cannot tell you why.

Migration 0011 stores in-database raster blocks for the first adapter. It uses `ST_Value` once per distinct pixel per batch and requires no GDAL linkage in the service. Direct GeoTIFF reads via `godal` remain a measured alternative if database load becomes limiting.

**Confidence note.** A 30-metre global model is coarse relative to the barriers being detected — a retaining wall is narrower than one cell. This is a known limitation, it is exactly why *Terrain confidence* in `SPECIFICATION.md` exists, and stops analysed at this resolution must carry lower confidence than stops analysed against a national model. It must not be presented as though it resolved the question.

### D7 — Self-hosted vector tiles and geocoding — *Proposed*

Map tiles are rendered from the same OSM extract and served as static files; the client uses MapLibre GL JS. Geocoding for address and place search runs against the same data, per *Locations* in `DESIGN.md`, which requires it not be a metered external dependency. Zone-name search needs no external lookup at all — the synced zone table already holds every name.

### D8 — The Go service in `service/`, as one peer directory among several

**Decided.** The Go service occupies **`service/`** and declares its own module, **`github.com/Caisesiume/TurfGPS/service`**. The client of *§ D2* occupies **`web/`**. `docs/` and `.claude/` sit alongside them as peers. **There is no module at the repository root.**

The reason is what this repository actually holds. Its primary artifact is documentation — the four specification documents, the requirements corpus, and the agent library — and the Go service is the newest thing beside it. (Live sizes are in `docs/Requirements/INDEX.md`, the agent directory, and the tree itself; this decision turns on the balance, not on a count, and does not restate one.) A module at the root would make the Go service the repository's *subject*, and it is not the subject; it is one peer among several, and the largest of them is prose. Layout is the first thing a reader infers structure from, and a root module would have them infer the wrong one.

**This premise was written against no code at all, and that is no longer the state.** `service/` landed with the first executable, so what was an absence is now a balance — narrowed, not reversed, as of 22 August 2026. The decision does not rest on prose staying the largest: it rests on this repository holding several peers, of which the service is one. What would reopen it is the service becoming the repository's subject, and that is a judgement about what the repository is for rather than a threshold in a count.

It also gives each deployable its own directory. *§ D2* builds the client as static files served independently of the service, and sibling directories make that separation structural rather than conventional — one build, one deployment unit, one directory each.

**What it costs.** The Go toolchain assumes the module sits at the repository root, and here it does not — so every Go command resolves against the directory it was run from, and **that directory, not the repository, is what decides which tree the command measured**. The cost is therefore permanent and it is carried per invocation: every command line, every `Makefile` recipe, and every CI job that reaches the Go toolchain sets its working directory explicitly, and a result reported without one says nothing about this repository. The gate commands and what each of them reports from the wrong directory are **not restated here** — *local-gates § Backend (Go)* is their one home, and the `Makefile` is where each recipe's directory is encoded.

**One stated cost is withdrawn, on 22 August 2026.** This section previously recorded the failure mode as a *vacuous pass*: that a Go gate run from the repository root finds no Go files rather than no faults, exits zero, and reports success either way. **That was measured false and is retracted.** It is recorded here rather than deleted because twelve statements elsewhere cited this section for it, and a claim removed in silence leaves its citations pointing at a heading that no longer says what they came for. The correction survives its retracted reason, and is the paragraph above: the directory is load-bearing because it decides what was measured, not because the wrong one is quiet about it.

---

## Runtime topology

```mermaid
flowchart TD
    B["Browser — React SPA<br/>MapLibre GL JS"]
    S["TurfGPS service — Go<br/>journey API · solve sessions, stateful<br/>optimizer · access classification<br/>explanation layer"]
    V["Valhalla<br/>routing: car + foot"]
    P[("PostGIS<br/>zones · OSM features · plans")]
    E[("DEM rasters<br/>elevation")]
    W["Zone sync worker<br/>scheduled"]
    T(["Turf API v7"])

    B -- "HTTP / JSON" --> S
    S --> V
    S --> P
    S --> E
    S -- "rank, held zones, region lords" --> T
    W -- "GET /v7/feeds/zone, every 20 min<br/>GET /v7/zones/all, monthly" --> T
    W --> P
```

Three properties of this shape are requirements rather than preferences:

**The service is stateful and long-lived.** Solve sessions live in it. Multiple instances would need session affinity so that edits reach the process holding the review. See [What a restart costs](DEPLOYMENT.md#what-a-restart-costs).

**Unconfirmed browser reviews** live only in service process memory ([Owner decision on #276](https://github.com/Caisesiume/TurfGPS/issues/276#issuecomment-8188101023)). The service enables reviews by default. The idle period starts at creation and defaults to 30 minutes. Only successful edits, including Undo, restart it. Expiry or a service restart requires replanning. The service saves no persistent draft. Confirmed plans retain their separate storage and expiry rules.

**The zone sync is never on a request path.** *Retrieving zones* below records `GET /v7/zones/all` as **rate-limited to one request per 30 minutes**, which holds regardless of how quickly the response transfers, and records the schedule: new zones from the zone feed every 20 minutes, every zone refreshed once a month. It is a scheduled worker writing to PostGIS, and the pipeline must tolerate the sync being mid-refresh or stale by up to the bound that section records.

**Nothing in a stored plan depends on the Turf API.** This is what makes *Never gate stored plans on the wizard* in `DESIGN.md` implementable: an outage degrades the volatile overlay and nothing else.

---

## Data sources and constraints

The Turf API is the sole source of zone and player data. Endpoint paths below target v7. Historical measurements and examples from v5 describe the original observations, not guaranteed counts or field frequencies.

**The general rate limit is one request per second per resource**, and it governs the whole API — `POST /v7/users` and `GET /v7/regions` no less than the zone endpoints. Where one endpoint is held more tightly than that, its own limit is recorded with it; `GET /v7/zones/all` is the only one that is. The monthly full sync runs far inside that limit, and the zone feed is held to the general one (*§ Retrieving zones*).

Two facts about zone data are product facts rather than integration ones and are stated in `SPECIFICATION.md` instead: *The coordinate is the target*, which is the modelling decision the API's silence about zone extent forces, and *Rounds*, which governs what ownership data means.

### API version

TurfGPS pins [Turf API v7](https://api.turfgame.com/v7) through `turf.APIVersion`. Use the versioned documentation and configure both sync URLs together. The client refuses other versions, including redirects across versions.

The client reads only the fields it needs. `isSupporter` does not affect held zones. Region and area `zones` counts do not identify a region lord. A region can carry `countryName: "World"` and `countryId` without a `country` code. Preserve its own name and id and leave the code absent.

### Zone geometry

The API returns a zone as a **single centre coordinate**. It exposes no radius, boundary, or extent of any kind.

A zone is nominally an area of about **25 × 25 metres**, sized to absorb ordinary GPS error. That figure is a guideline rather than a guarantee: zone shapes and sizes **vary considerably**, because each zone is adjusted to fit the place it is put. The API exposes nothing about the shape or size of any individual zone.

### Distance between zones

Zone placement guidelines call for at least **200 metres between zones**. This is a guideline applied when zones are created, not an invariant the system may rely on, and it has known exceptions.

Water zones are the clearest case: they are commonly closer together than 200 metres, and often considerably closer.

The system must therefore treat inter-zone distance as something to measure per pair, never as a value that can be assumed to exceed a threshold. Any logic that would break if two zones were fifty metres apart is incorrect.

The guideline remains useful as a rough expectation for candidate density in ordinary terrain. It must not become an assumption in the cost model.

### Retrieving zones

Three endpoints return zones.

`GET /v7/zones/all` returns every zone in the game, refreshed at least hourly, limited to **one request per 30 minutes**. This is the primary source for candidate discovery. The system maintains its own periodically-synced copy with a spatial index, and resolves route corridors against that local copy.

The following properties of this endpoint shape the architecture. Except where noted, each was counted across the **complete** v5 response of 3 August 2026 — every one of its 154,845 records, not a sample, and deliberately not taken from the bounding-box endpoint, which returns a strict superset and would not answer the question.

**It omits ownership entirely.** `currentOwner` and `dateLastTaken` are absent from every record — confirmed across all 154,845, not sampled. It carries the stable data and nothing round-scoped. The local copy therefore answers *which zones exist and what they are*, but never *who holds them*. Ownership does not come from the sync. For the user's *own* holdings — all the first release needs — it comes from the `zones` array returned by `POST /v7/users`, per *The user's held zones are already known*. `POST /v7/zones` returns per-zone ownership should it ever be needed, but the first release does not require it.

**Which fields it carries, and which are optional.** These ten are the whole of it; no other key appears on any record.

| Field | Present | Note |
|---|---|---|
| `id` | 100.00% | the zone's primary key |
| `name` | 100.00% | |
| `latitude`, `longitude` | 100.00% | two scalars, not a coordinate pair |
| `dateCreated` | 100.00% | required by *Takeover rate* in `CalculationSpecification.md` |
| `totalTakeovers`, `takeoverPoints`, `pointsPerHour` | 100.00% | |
| `region` | 100.00% | an object; its own subkeys are not uniform, below |
| `type` | **15.91%** | 24,643 zones; absent from the other **84.09%** |

That this list contains no radius, boundary, or extent field is the measured basis for *Zone geometry* above.

**`type` is optional, and this is the field a schema gets wrong.** It is present on fewer than one zone in six. A column declared `NOT NULL` fails on 130,202 of 154,845 records. Nothing may treat an absent `type` as an anomaly or a sync defect; absence is the ordinary case.

**`region` is an object whose subkeys are also not uniform.** `region.name` and `region.id` are on 100.00% of records, but `region.country` is on **97.00%** and `region.area` on **96.66%**. Where `country` is missing — 4,638 zones — the country's name is carried in `region.name` instead, and `area` is usually missing too: Ireland (478 zones), Spain (372), Australia (300), Italy (248) and France (232) head a list that has neither subkey. **A group-by on `region.country` silently drops those 4,638 zones rather than failing**, which is the failure mode to design against: the aggregate looks complete and is not.

**`dateCreated` is near-immutable, but it is not immutable.** Of the **138,830** zone ids present in both the January 2025 and August 2026 dumps, **exactly one** changed its `dateCreated` across nineteen months: id `660960`, which moved from `2024-04-28` to `2025-10-30` while its coordinates shifted slightly and its `totalTakeovers` continued upward from 7 to 10 — a zone evidently re-sited and re-dated under the same id rather than replaced with a new one.

One record in 138,830 is not a reason to re-fetch, but it is a reason not to model the field as write-once-forever. A row inserted once and never updated keeps a `dateCreated` the API has since revised, and any rate derived from it is then computed against the wrong denominator — for id `660960`, ten takeovers over nine months rather than over twenty-seven, inflating its derived rate roughly threefold. **The sync must therefore update `dateCreated` on existing ids, not only insert it with new ones**, and an upsert keyed on `id` that refreshes the mutable columns is sufficient. No detection mechanism is required; the ordinary refresh carries it, provided the write path is not written to skip fields it assumes are constant.

**It is large, and the rate limit — not the download — is what keeps it off the request path.** On **3 August 2026** the complete response returned **154,845 zones in 43,260,217 bytes (43.26 MB) in under 20 seconds**, well-formed and complete, uncompressed and without gzip even being requested — which the API itself recommends and which would reduce it further. That is **279.4 bytes per zone**, near-exact against the ~278 recorded earlier.

An earlier note in this section described a partial download reaching ~82,000 zones and 23 MB before timing out at five minutes. **That observation no longer reproduces and has been replaced by the measurement above.** Extrapolated to the full corpus it implied about **9.5 minutes** for a transfer that now completes in **under 20 seconds** — so anyone sizing the sync against it would budget for something close to thirty times the time actually required, and would design around a timeout problem that no longer exists.

**The architectural conclusion is unchanged, because it never rested on the download being slow.** The sync must be a background job on a schedule, never anything that happens on a request path — and that follows from the **one request per 30 minutes** limit alone: a response that arrives in 20 seconds is still a response the system may only ask for twice an hour. The pipeline must tolerate the sync being mid-refresh, and the copy being stale by up to the bound: **the time since the last successful zone-feed run, the copy being stale after one hour without one** (Owner decision, 20 October 2026, #20). Point values are not what the bound measures; they change monthly, and the monthly full sync below refreshes them.

`POST /v7/zones` returns zones by name, by id, or within a bounding box, and accepts several areas in one request body. This is the fallback and the means of refreshing volatile per-zone fields. Its area constraint is a **product, not a per-axis limit**: a request is rejected when

```text
(northEast.latitude − southWest.latitude)
    × (northEast.longitude − southWest.longitude) > 0.05
```

Tiling logic must respect the product. Splitting a corridor into tiles far below the permitted area multiplies request count for no benefit.

`GET /v7/feeds/zone` returns newly created zones. `afterDate` filters by time. The [feed documentation](https://api.turfgame.com/v7#feeds) describes at least 30 minutes of coverage and warns that the feed can reset. Keep the 20-minute interval and use the monthly full sync for reconciliation.

**The sync schedule** (Owner decision, 20 October 2026, #20). New zones come from `GET /v7/feeds/zone` **every 20 minutes**, with `afterDate`, through the process-wide Turf budget. A full `GET /v7/zones/all` runs **on the first Sunday of each month at 16:00 Europe/Stockholm**, to update every zone with its monthly points change. **Takeovers are not polled**: the copy stores no ownership, so nothing would consume them. A new zone the feed misses stays missing until the next monthly full sync, and that consequence is accepted. An existing zone's coordinates also refresh only at the monthly full sync, because the feed carries only new zones: a zone moved after one full sync is held at its old site until the next, and the staleness bound counts feed runs only, so it does not mark a result built on that coordinate. **The Owner accepts coordinate age of up to 35 days for existing zones**, first Sunday to first Sunday; **beyond 40 days without a successful full sync, results are marked** (#35, FR-034) (Owner decisions, 20 October 2026: [acceptance](https://github.com/Caisesiume/TurfGPS/pull/236#issuecomment-6285155435), [bound](https://github.com/Caisesiume/TurfGPS/pull/236#issuecomment-6287429328)).

### Player data

`POST /v7/users` accepts a username and returns the player's `rank`, `blocktime` in seconds, `pointsPerHour`, `uniqueZonesTaken` as a count, `medals` as an array of ids, and `zones` as an array of currently-held zone ids.

`blocktime` is **not** takeover duration. It is the period a zone stays locked after a player has taken it, before it can be taken again. It is returned per player because it varies by rank. It must not be used as a component of stop time — see *Takeover time* in `CalculationSpecification.md`. Takeover duration is not exposed by the API at all.

#### The user's held zones are already known

`POST /v7/users` returns a `zones` array containing **exactly the zone ids the user currently holds**. In a v5 cross-check, six sampled ids each matched the corresponding zone's `currentOwner`.

The ownership indicator shown during review is therefore a **set-membership test against data already in hand**, not a lookup. The list is fetched once at the start of a review session — in the same call that supplies rank — and every zone shown during that review is checked against it locally.

No per-zone request is made, and **no cache is required**. One call answers the question for every zone in the route.

This is possible because the indicator answers only *do I own this zone*. It deliberately says nothing about who else might hold a zone, which would require querying each zone individually. That information has no use in the first release: the user is deciding whether a zone is worth their time, and another player's ownership does not change that.

Staleness is bounded by the age of that single fetch, and refreshing it means repeating one call, not many. How the age is surfaced is defined under *Zones the user already owns* in `DESIGN.md`.

### Region lords

`GET /v7/regions` returns every region together with its current `regionLord` in a single response. The v5 sample had 344 regions, 158 with a lord. `POST /v7/regions` returns the same for specific region ids.

The only use this system has for the data is determining whether the user holds a region lordship *anywhere*, because the Region Lord takeover bonus applies globally rather than per region. That is a scan of one response for the user's id, not a per-zone join. See *Bonuses that reduce takeover time* in `CalculationSpecification.md`.

Region lordship changes hands during play and is volatile data.

Consequently, rank, medal progress, and current zone ownership are all **available** from a single call. Only the *list* of zones a player has previously taken is unavailable; the API exposes a count alone. Anything in the specification that treats ownership or medals as inaccessible is constrained by product choice, not by data availability.

### Volatile and optional fields

Every zone carries `takeoverPoints`, `pointsPerHour`, and `totalTakeovers`. `currentOwner` and `dateLastTaken` are sometimes **absent**, and must be treated as optional rather than assumed present.

Their absence does **not** mean the zone has never been taken. Both fields are **round-scoped**: they describe the current round only, and are absent for a zone nobody has taken since it began.

`currentOwner` resetting at each round boundary is confirmed. `dateLastTaken` is strongly indicated by sampling: across roughly 1,150 zones, every recorded value fell within a single continuous window with a hard floor and nothing before it, while 39 zones reported no date at all despite carrying between 19 and 318 lifetime takeovers. A lifetime field would not behave that way. The floor also reveals the current round's start date, which is useful in its own right — the system can derive it from the data rather than tracking a calendar.

The absence of `currentOwner` is therefore a useful positive signal rather than missing data: it identifies a zone nobody holds this round.

Ownership changes continuously, and point values change monthly. Any locally cached copy is a snapshot, and a recommendation's confidence should reflect the age of the data it was built from.

---

## Data strategy

### Global data first, local data as enhancement

The design prefers **globally-available data sources** — worldwide map, routing, and elevation data — as the baseline everywhere, rather than assembling a set of national datasets and thereby defining a boundary the product has no reason to have. The requirement this serves is *Geographic scope* in `SPECIFICATION.md`: the product must not be a system that only works in certain countries.

Where better country-specific data exists, it is added as an **enhancement** rather than a prerequisite. National elevation models, cadastral data, official road attributes, and pedestrian-path datasets are all richer than the global equivalents in the countries that publish them, and using them where available is how the primary markets get better results.

### Ports and adapters

This implies a specific architectural shape: data sources sit behind **adapters against a common interface**, and the pipeline consumes the interface rather than any particular provider.

Adding a country's dataset is then implementing an adapter and registering it, not modifying the optimizer. Several adapters may contribute to the same journey, with the best available source used for each kind of data in each place, and the global provider serving as the fallback that guarantees an answer everywhere.

The ports:

| Port | Responsibility | First implementation |
|------|----------------|---------------------|
| `RoutingProvider` | Car and pedestrian routes, matrices, edge attributes at a point | Valhalla; openrouteservice registered alongside |
| `ElevationProvider` | Point and profile sampling | Copernicus GLO-30 |
| `ZoneRepository` | Zone lookup, corridor queries, activity baseline | PostGIS |
| `ZoneSyncStore` | The sync's run record, staging, and one-transaction merge | PostGIS |
| `ZoneSyncLock` | The sync's exclusive lock, shared with any migration that touches `zone` | PostgreSQL advisory lock |
| `TurfClient` | Player rank, held zones, region lords, zone sync | Turf API v7 |
| `PlanStore` | Short-code plan persistence and expiry | PostGIS |
| `AccessMarkings` | The marked ways, barriers and areas a car leg's edges cross, and the least run at a location (*§ The access-marking tables*) | PostGIS |
| `Geocoder` | Address, place, and zone-name resolution | Self-hosted; zone names local |

`ZoneSyncStore` and `ZoneSyncLock` are the sync worker's write side; `ZoneRepository` stays the read side, and the only one of the three a request may reach.

The requirement this places on the rest of the system is that **every consumer of external data must tolerate varying quality**, because coverage differs between one part of a route and another. That is already true of the confidence model under *Terrain confidence* in `SPECIFICATION.md`, which extends naturally to provenance: a stop analysed against a two-metre national elevation model is more confident than one analysed with a global thirty-metre model, and the recommendation must say so.

The purpose is a platform that improves by adding sources rather than by being rewritten, and that never has to tell a user their country is unsupported.

---

## The call budget

The naive pipeline — one routing call per candidate stop, per route alternative, per journey — reaches thousands of external calls for a single query. Against a metered routing provider this is prohibitive, and against any provider it is slow.

The per-journey external call volume must therefore be **bounded and known**. Two mechanisms bound it, and they compose.

**Self-hosting changes the unit.** Against a metered provider, a routing request is a cost. Against a local Valhalla, it is a function call over a warm tile cache. The constraint becomes latency and CPU, not money. This is why self-hosting the routing and elevation services is the primary path and commercial APIs are the fallback rather than the other way round.

**Matrix batching bounds the count.** `sources_to_targets` collapses each alternative's candidate set into a small number of matrix calls. The cap in *Bounding the candidate set* in `CalculationSpecification.md` — 300 candidates per alternative — is what makes the matrix a fixed, known size.

**Count access checks per checked car leg** (ADR-0008). A single Valhalla `route` call can return several alternatives for the same leg. Each alternative the planner checks adds one `trace_attributes` call to Valhalla and one PostGIS statement to read access markings, even if the planner later rejects it.

Each re-request in [Avoiding, not only refusing](#avoiding-not-only-refusing) adds another `route` call. The planner checks the new route with its own trace and statement. A request that returns no route incurs neither. The planner’s attempt bound limits re-requests for a refused leg. Its value remains open in [What is not decided](#what-is-not-decided).

**Turf API calls per journey are already bounded and small:** one `POST /v7/users` for rank, held zones, and medals; one `GET /v7/regions` for the Region Lord flag. Zone data comes from the local sync, which removes zone fetching from the per-journey cost entirely. None of these scales with candidate count.

```mermaid
sequenceDiagram
    participant U as Browser
    participant S as TurfGPS service
    participant T as Turf API v7
    participant P as PostGIS
    participant V as Valhalla
    participant E as DEM

    U->>S: journey: origin, destination, budget
    S->>T: POST /v7/users — rank, held zones, medals
    S->>T: GET /v7/regions — Region Lord flag
    loop per car leg
        loop initial request and each re-request within the attempt bound
            S->>V: route (may return general route alternatives)
            loop per returned route
                S->>V: trace_attributes (shape_match=edge_walk)
            end
            loop per checked route
                S->>P: check access markings in one statement
            end
        end
    end
    loop per route alternative
        S->>P: corridor query, capped candidate set
        S->>V: sources_to_targets matrix
        S->>E: sample elevation along access paths
    end
    S-->>U: progressive results, then full alternatives
```

**The concrete figures are not yet computed** and this section is incomplete until they are. They depend on the corridor arithmetic in *Bounding the candidate set* in `CalculationSpecification.md`, and stating a number here before doing that arithmetic would produce exactly the invented constant the repository's conventions forbid.

### The cost consequence

Serving every country where Turf has zones makes this decision larger, not smaller, and it must be taken with the full picture in view.

Self-hosting a global routing and elevation stack is a substantially heavier undertaking than self-hosting one country's. Metered global APIs avoid that but reintroduce the per-journey cost problem the pipeline cannot afford. The adapter pattern makes the choice **replaceable** rather than permanent, which is its real value here — but it does not answer it, and this document must.

---

## Persistence and cross-device transfer

*Route persistence* in `SPECIFICATION.md` requires confirmed routes to survive an arbitrary interval, complete with the candidate set and computed costs behind them. *No accounts* there records the consequence: **a route planned on a computer cannot appear on a phone.**

Three options close that gap without introducing accounts:

* **A shareable link that encodes the plan**, letting the user move it between devices themselves. Simple, but the full stored state is far too large to fit in a URL — only the confirmed plan could travel this way.
* **File export and import**, which has the same property and no size limit, but is clumsy on mobile.
* **Anonymous server-side storage keyed by a short code**, where the user is given a code or link that retrieves the plan elsewhere. This carries no login, no personal data, and no identity — but it does mean routes live on a server, which is a step toward the thing being avoided.

**The proposed resolution is anonymous server-side storage keyed by a short code.**

It is the only one of the three that can carry the full stored state; a plan complete with its candidate set and cost model will not fit in a URL. The others would force a reduced stored route, losing the ability to re-solve without rerunning the pipeline.

It is not an account. There is no email address, no password, no login, and no identity — only an opaque key that retrieves a plan. The code is held in local storage automatically, so the usual case never requires the user to see or type it, and it can be shown or shared when they want the plan on another device.

Two obligations come with it:

* **Expiry.** Stored plans should expire — ninety days is a reasonable default — so that storage is bounded and abandoned plans do not accumulate indefinitely. Reopening a plan restarts the clock, per *DESIGN.md § Returning to a stored plan*. **The reset needs a ceiling above it, proposed at twelve months from creation.** The ninety-day clock bounds an *abandoned* plan and only that: a plan reopened every eighty-ninth day is retained forever, and by the obligation below, what it retains is a dwelling coordinate. A plan should therefore be deleted at most **twelve months after it was created**, however often it has been opened. The two are independent — reopening extends the ninety days exactly as `DESIGN.md` specifies, and nothing extends the ceiling.

  Twelve months is **a proposed default, not a measured result** — a concrete number to argue against. It is longer than any plausible reuse cycle for a single journey: a route still being opened after a full year of Turf rounds has had its value, and re-planning it costs the user one search. It is short enough that the store never holds a dwelling coordinate indefinitely on the strength of habit alone. And it is the only bound that makes the store's worst case computable — one year of plan creation, independent of how users open things — which the ninety-day rule by itself does not give. It bounds **the life of a stored plan** and nothing else; the twelve months appearing under *CalculationSpecification.md § Proposed adjustment* bounds a **zone's age** and is an unrelated figure that happens to share a value. Neither constrains the other, and either may move without the other moving.

  **One consequence belongs in `DESIGN.md` rather than here, and was reflected there on 6 August 2026.** *DESIGN.md § Returning to a stored plan* had stated that a route in active use is never lost to a timer; a ceiling makes that conditional, because at twelve months an actively used plan is deleted. That section now names the two clocks separately and carries the deletion through the expired-code path it already specifies, so the assurance it gives is the one the ceiling allows.
* **Personal data.** **A plan holding only coordinates and zone identifiers is not free of personal data**, and treating it as though it were understates what is stored. A plan carries an **origin the user typed**, and for many journeys that origin is their home. A precise dwelling coordinate, held under a stable identifier alongside the date it was planned, is personal data in substance whatever it is called. It **cannot be designed out** — the product cannot plan a route from an origin it does not know — so the controls that matter are retention and access, not omission. The user's Turf username is the separable part: either keep it out of the stored object, or state its retention explicitly. The first is simpler and is the recommendation.

This keeps the no-accounts decision intact while closing the cross-device gap that would otherwise undermine the persistence requirement.

---

## The schema

This is the schema *§ Still owed by this document* has owed since the document was written: the synced zone table, the plan store behind `PlanStore`, and the bookkeeping the sync needs to be auditable. It is a **proposal**. No DDL has been applied to a live database; the `migrations` job applies and verifies 0001 only on a throwaway PostGIS (*§ The indexes*) — and that is the reason to settle the design now rather than later, when every choice below costs a migration against a live table instead of a paragraph.

Every figure in this section was measured against the complete zone response of 3 August 2026 — all 154,845 records — unless it says otherwise. Where a figure depends on when the corpus was read, the instant is stated with it. **The reference instant is `2026-08-03T10:10:09Z`**, the moment the dump was retrieved. It is stated rather than implied because an age-dependent figure without its clock cannot be re-derived, and the first draft of this section was wrong by two hours for exactly that reason: the retrieval time was read off a local Stockholm wall clock and recorded as though it were UTC.

### The queries the schema exists to serve

The schema is derived from these five queries and from nothing else. Each is written before the table it reads, because the index falls out of the query and never out of the entity diagram.

**Q1 — corridor containment.** Given a route as a line and a half-width in metres, return every zone inside it with the columns the cost model consumes. This is the query on the request path, and the one whose latency is the product.

```sql
SELECT id, name, latitude, longitude, date_created, total_takeovers,
       takeover_points, points_per_hour, type_id
FROM   zone
WHERE  ST_DWithin(geom, $1::geography, $2);
```

Measured result sizes, over five representative routes:

| Route | 1 km half-width | 5 km | 15 km |
|---|---:|---:|---:|
| Within Stockholm (~9 km) | 156 | 1,061 | 4,089 |
| Stockholm → Uppsala (~65 km) | 610 | 2,861 | 5,935 |
| London → Manchester (~260 km) | 387 | 2,048 | 6,468 |
| Östersund → Umeå (~350 km, rural) | 189 | 805 | 1,186 |
| Stockholm → Göteborg (~400 km) | 819 | 3,857 | 8,874 |

**Q2 — the activity baseline.** For a candidate zone, the nearest 100 zones bounded to 25 km, whichever limit binds first, per *CalculationSpecification.md § The activity baseline*. This runs once per candidate, so it is written as a lateral join over the corridor result rather than as one query repeated thousands of times.

```sql
SELECT c.id, n.id AS neighbour_id, n.total_takeovers, n.date_created
FROM   candidate c
CROSS  JOIN LATERAL (
         SELECT z.id, z.total_takeovers, z.date_created
         FROM   zone z
         WHERE  ST_DWithin(z.geom, c.geom, 25000)
           AND  z.id <> c.id
         ORDER  BY z.geom <-> c.geom
         LIMIT  100
       ) n;
```

The distance bound sits in the `WHERE` clause and not in a filter applied after the ordering, because only there can the index use it. Measured over 1,200 random zones, the number of zones within 25 km is **p50 = 575, p90 = 2,831, p99 = 5,621, max = 5,914** — so the inner scan typically discards several hundred rows to keep a hundred, and **85.75%** of the time the count binds before the radius does. In the remaining **14.25%** the radius binds, and in **5.25%** of cases fewer than 20 zones lie within it, which is the guard *CalculationSpecification.md § Proposed adjustment* already specifies firing.

**Q3 — plan lookup by code.** One row by primary key, with expiry enforced in the predicate rather than in application code, so that an expired plan is unreadable even if the sweep has not yet run.

```sql
SELECT payload, schema_version
FROM   plan
WHERE  code = $1 AND expires_at > now();
```

**Q4 — the expiry sweep.** A scheduled delete, discussed under *§ The plan table*.

**Q5 — the sync merge.** 154,845 staged rows reconciled against the table, in one transaction. Discussed under *§ The sync write path*.

Nothing else queries the zone table. In particular **no query in the pipeline filters or groups by region, area, country, or type** — those columns are projected out of a result set Q1 has already selected. That fact decides several indexes below, by deciding that they are not created.

### The zone table

Seventeen columns. Nine come from the API directly, five are the flattened `region` and `type` objects, one is derived, and two are bookkeeping.

```sql
CREATE TABLE IF NOT EXISTS zone (
    id               integer      PRIMARY KEY,
    name             text         NOT NULL,
    latitude         double precision NOT NULL,
    longitude        double precision NOT NULL,
    geom             geography(Point, 4326)
                     GENERATED ALWAYS AS (
                       ST_SetSRID(ST_MakePoint(longitude, latitude), 4326)::geography
                     ) STORED,
    date_created     timestamptz  NOT NULL,
    total_takeovers  integer      NOT NULL,
    takeover_points  smallint     NOT NULL,
    points_per_hour  smallint     NOT NULL,
    type_id          smallint,
    region_id        smallint     NOT NULL,
    region_name      text         NOT NULL,
    region_country   text,
    area_id          integer,
    area_name        text,
    first_seen_at    timestamptz  NOT NULL,
    last_changed_at  timestamptz  NOT NULL,

    CONSTRAINT zone_lat_range        CHECK (latitude  BETWEEN  -90 AND  90),
    CONSTRAINT zone_lon_range        CHECK (longitude BETWEEN -180 AND 180),
    CONSTRAINT zone_takeovers_nonneg CHECK (total_takeovers >= 0)
);
```

The widths are measured, not guessed. `id` runs 71 to 811,670 and fits `integer`. `total_takeovers` reaches **84,321**, which does **not** fit `smallint` — a plausible-looking choice that fails on real data. `takeover_points` runs 65 to 185 and `points_per_hour` runs 1 to 9, both comfortably `smallint`. `region_id` runs 95 to 469, `area_id` runs 1,797 to 4,682, `type_id` runs 3 to 23. Every one is a non-negative integer on every record, and none is ever fractional.

**`latitude` and `longitude` are stored as scalars even though `geom` is derived from them, and that redundancy is the point.** If only the point were stored there would be nothing left to check the axis order *against* — the swap becomes unfalsifiable the moment the row is written. Keeping the source scalars is what makes the guard under *§ Geometry, SRID, and the coordinate guard* possible at all. The API returns two scalars rather than a coordinate pair, per *§ Retrieving zones*, so this stores what the API actually sends and derives the pair once, in DDL.

**`type_name` is not stored.** Across 154,845 records the `type` object holds **eleven** ids, each with exactly one name and no disagreement anywhere: `3` Water Zone, `6` Winner Zone, `8` Bridge, `9` Holy, `13` Train Station, `14` Castle/Fort, `15` World Heritage, `16` Ruins/Ancient Remains, `21` Monument, `22` National Park, `23` Summit. Storing the name repeats eleven strings across 24,643 rows and carries nothing the id does not. The sync counts any id outside that set and reports it rather than inventing a label for it.

**`type_id` is nullable, and this is the field a schema gets wrong** — as *§ Retrieving zones* already records, `NOT NULL` fails on **130,202** of 154,845 records. `region_country`, `area_id` and `area_name` are nullable for reasons the next section gives.

### The two absences, and the test that keeps them absent

`currentOwner` and `dateLastTaken` are absent from every one of the 154,845 records. There are therefore **no columns for them**, and there must never be: they are round-scoped, per *§ Volatile and optional fields*, and a synced table that acquires a round-scoped column acquires a rollover problem it currently does not have.

Documenting that is not enough, because the failure is an *addition* made later by someone who has not read this paragraph. The mechanism is a **set-equality test** over the live catalogue of a migrated copy, in `migrations/0001_zone_store.verify.sql`; run in CI by the `migrations` job:

```sql
SELECT array_agg(column_name ORDER BY column_name)
FROM   information_schema.columns
WHERE  table_schema = 'public' AND table_name = 'zone';
```

asserted **equal, as a set**, to the seventeen literal names:

```text
area_id, area_name, date_created, first_seen_at, geom, id, last_changed_at,
latitude, longitude, name, points_per_hour, region_country, region_id,
region_name, takeover_points, total_takeovers, type_id
```

Equality in **both** directions is the whole design, and the direction that matters is the unusual one. A test asserting *these columns exist* cannot fail when a column is added, and a column being added is precisely the event being guarded against. A test asserting *no more than these exist* fails the moment `current_owner` appears, with a message naming it. The other direction catches the opposite drift: a field the sync writes that has quietly lost its column.

That is also why the column list above is worth reading carefully. It is not documentation of the table; it is the assertion, and the table is checked against it.

### The region hierarchy is not a tree

The obvious normalisation — a `country` table, a `region` table keyed to it, an `area` table keyed to the region — cannot be built from this feed. Three measured facts kill it, and they are recorded here because the normalisation is the attractive answer and will be proposed again.

**First, `region.country` is not the country of a zone.** It carries **eleven** values, all two lowercase letters: `se` (56,508 zones), `gb` (49,444), `de` (18,047), `dk` (7,691), `fi` (6,188), `no` (4,830), `nl` (2,104), `us` (1,984), `kr` (1,884), `jp` (1,362), `is` (165). Those eleven are the countries Turf has subdivided into regions. **Every other country is itself a region**: 181 region ids whose `region.name` *is* a country name — Ireland, Spain, Australia, Italy, France, Greece, Switzerland, Poland and 173 more — carry no `country` subkey at all, and account for the 4,638 zones *§ Retrieving zones* warns a group-by silently drops. So the country of a Swedish zone is the code `se` in one field, and the country of an Irish zone is the string `Ireland` in a different field, in a different vocabulary. A `country` dimension would need a name-to-code mapping the sync cannot derive, for 181 values, maintained by hand.

**Second, area is absent in two unrelated ways.** All 4,638 country-less zones also lack an area — that correlation is exact, not approximate. But a further **538** zones do carry a country and still have no area: 531 in `kr`, 6 in `no`, 1 in `us`. So `area_id` is nullable for two different reasons and `NOT NULL` would fail on 5,176 records.

**Third, and decisively, area does not nest inside region.** Two area ids sit under two different region ids each: area `3157` (Gyeongsangnam) under regions `169` and `171`, four zones; area `3068` (Hendrik-Ido-Ambacht) under regions `118` and `169`, two zones. Six zones out of 154,845 — 0.004% — and enough. A table `area(id PRIMARY KEY, region_id NOT NULL REFERENCES region)` **fails its precondition audit against real data**, today, before it is ever written. Nor is this a transient defect: both straddles are present in the January 2025 dump as well, and across the 18.92 months between the two dumps **no area id changed its parent region set at all**.

So region and area are stored **denormalised on the zone row**: `region_id`, `region_name`, `region_country`, `area_id`, `area_name`. It costs roughly 30 bytes a row and removes two joins from Q1, which is the query on the request path. What would have been foreign keys become assertions the sync checks and reports: across the corpus, **zero** region ids carry more than one name and **zero** area ids carry more than one name, and the sync counts violations rather than refusing the response.

Two related facts, recorded so nobody keys on the wrong thing. Region *names* are not unique — `Georgia` is both region `323` and region `432`, the country and the US state. Area names are worse: **25 area names are shared by more than one area id**, including several Korean district names used by three or four cities each. The id is the key; the name is a label. In the v5 sample the zone table saw only **335** of the 344 regions `GET /v5/regions` returned, per *§ Region lords* — nine regions have no zones — so a region table built from this feed would be incomplete as well as mis-shapen.

### What becomes a constraint

A property measured true today is not thereby a constraint. The test is not *is it true* but *should a violation abort the sync* — because that is what a constraint does: it takes the whole 154,845-row transaction down and leaves the month's refresh unapplied, with the next attempt one retry interval away (the all-zones interval plus the fetch deadline, #237), failing again for as long as the violating record stands.

| Property | Measured on the corpus | Enforced? |
|---|---|---|
| `id` unique | 154,845 of 154,845 | **Yes** — `PRIMARY KEY`. It is the upsert's conflict target; without it the write path has no meaning. |
| `latitude` within [−90, 90], `longitude` within [−180, 180] | holds; observed −54.499085 to 78.654199 and −178.412541 to 178.834506 | **Yes** — `CHECK`. Cheap, and the only declarative thing between a swapped write and a valid-looking row. Its reach is small; see the next section. |
| `total_takeovers >= 0` | min 0, max 84,321, zero negatives | **Yes** — `CHECK`. |
| `region_id` present | 154,845 of 154,845 | **Yes** — `NOT NULL`. |
| `name` unique | 154,845 distinct names, zero collisions | **No.** Nothing documents uniqueness as a guarantee, Turf may permit a collision tomorrow, and a `UNIQUE` index would abort an entire sync over a cosmetic property. Counted and reported instead. |
| `total_takeovers` never decreases | zero decreases across 138,830 ids over 18.92 months | **No.** A `CHECK` cannot express it; it needs a trigger, and a trigger's only power here is to abort a sync carrying real upstream data. Counted and reported. |
| `takeover_points` within [65, 185], `points_per_hour` within [1, 9] | holds today | **No.** Both moved on **25,949** rows — 18.69% — between the two dumps, and always together, which reads as Turf recalibrating scoring. Freezing today's observed range would abort the sync the next time that happens. The `smallint` width carries the only constraint worth having. |
| `date_created <= now()` | zero future-dated records at the reference instant | **Cannot be a constraint.** PostgreSQL rejects a `CHECK` containing a non-immutable function, and `now()` is not immutable. This is a real gap rather than a stylistic one: *CalculationSpecification.md § Takeover rate* has no guard for a negative divisor. It becomes a **staging-table assertion** in the sync, checked before the merge. |
| `type_id` present | fails on 130,202 | **No.** |
| `region_country` present | fails on 4,638 | **No.** |
| `area_id` present | fails on 5,176 | **No.** |
| `area_id` nests within one `region_id` | **fails on 2 area ids, 6 zones** | **No, and it cannot be.** See the previous section. |

The pattern is worth naming. Four properties are enforced and six are merely true. The difference is not confidence — the six are as well measured as the four — but consequence: **enforcing a property whose violation is Turf's decision to make converts an upstream data change into a local outage.**

### Geometry, SRID, and the coordinate guard

The type is `geography(Point, 4326)`, and the SRID is written explicitly everywhere it could be defaulted.

`geography` rather than `geometry` because the distances the pipeline computes are metres on the ellipsoid at every scale from **28.93 m** — the closest pair of zones found in an 11,690-zone sample — to 800 km, and because the corpus spans latitudes −54.50 to +78.65 and longitudes −178.41 to +178.83, with **125 zones east of 170°E and 3 west of 170°W**. No single projected SRID covers that, and `geometry` in 4326 would measure in degrees, which are not a unit of distance. `geography` also crosses the antimeridian correctly with no special case, which a planar type does not.

**`geom` is a generated column, and that is the primary defence.** The axis order appears exactly once, in DDL, inside `ST_SetSRID(ST_MakePoint(longitude, latitude), 4326)`. `ST_MakePoint` takes X then Y — longitude then latitude — which is the exact inversion the deleted prototype got wrong when it indexed `[latitude, longitude]` under a convention specifying `[longitude, latitude]`. A generated column means **the write path never supplies the point and therefore cannot invert it**. Moving the mistake out of code that runs thousands of times and into the one line reviewers actually read is worth more than any test.

The test exists anyway, because the one line may be wrong.

**A range check is not that test, and the corpus says why.** Under a table-wide swap, `CHECK (latitude BETWEEN -90 AND 90)` fires only on rows whose true longitude exceeds 90°. That is **5,982 rows — 3.86%** of the corpus, and all of them are in Korea (1,884), the United States (1,744), Japan (1,362), Australia (299), Thailand (163), New Zealand (152), China (87) and Canada (56). **In all six primary markets of *§ D5* — Sweden, the UK, Germany, Norway, Denmark and Finland — the number of rows a latitude range check would catch is zero.** Swedish longitudes run 10.99° to 24.17°; British, 0.00° to 8.57°. A developer writing a fixture from Nordic data — which is what a Turf developer writes, and what the prototype used — gets a check that cannot fail. For **96.14%** of the corpus a swapped coordinate is still a coordinate PostGIS accepts without complaint.

**The guard is three assertions against a migrated copy, in `migrations/0001_zone_store.verify.sql`; run in CI by the `migrations` job.** It uses two real zones from the corpus, with the expected distances computed independently by Vincenty on the WGS84 spheroid.

*Assertion 1 — a known distance.* Zone `8240` **VonScheeles** (59.346932, 18.021527) and zone `119704` **StGravkoret** (59.354872, 18.029727) are **1000.0006 m** apart. `ST_Distance(a.geom, b.geom)` must equal that to within 1 mm. The pair was chosen for being almost exactly a kilometre apart, because a fixture whose expected value is memorable is a fixture someone will notice has changed.

*Assertion 2 — the axis order, named.* For every row, `ST_Y(geom::geometry) = latitude` and `ST_X(geom::geometry) = longitude`. This is what makes storing the raw scalars worthwhile: the assertion compares the derived point against the source values, so its failure message says *which axis*, rather than reporting a distance wrong by some factor and leaving the reader to work out why.

*Assertion 3 — the fixture is capable of failing.* Swapping the fixture's own coordinates must change the computed distance by more than the tolerance. For the pair above the swap gives **1237.1695 m**, a factor of **1.2372**. Without this assertion the guard can be silently defanged by someone substituting a better-looking pair — and the corpus contains **27 zones whose latitude and longitude are within one degree of each other**, any of which would make assertions 1 and 2 pass under a swap. A test that does not check it can fail is a test that reports success either way.

Two further things that fixture pins, both silent failures otherwise. That 1.2372 factor is the danger expressed as one number: **a coordinate swap in Stockholm produces a distance 24% too large — not an absurdity, a plausible figure.** Nothing in a log would look wrong. And `ST_Distance(geography, geography)` defaults to the spheroid; passing `false` for `use_spheroid` selects a sphere and returns **997.7710 m** for the same pair, off by 2.23 m or 0.223%. On the long leg — zone `8226` **Riksgatan** to zone `346` **QueensPark**, **398,139.0284 m** — the sphere is off by 1,264 m, 0.318%. A millimetre tolerance means the fixture pins the spheroid setting too, at no extra cost.

### The indexes

Two on `zone`, two on `plan`, three on the sync log. That is all of them.

```sql
-- zone
zone_pkey                     btree (id)          -- implicit, from PRIMARY KEY
CREATE INDEX CONCURRENTLY IF NOT EXISTS zone_geom_gist ON zone USING gist (geom);

-- plan
plan_pkey                     btree (code)        -- implicit, from PRIMARY KEY
CREATE INDEX CONCURRENTLY IF NOT EXISTS plan_expires_at_idx ON plan (expires_at);

-- sync_run
sync_run_pkey                 btree (id)          -- implicit
CREATE INDEX CONCURRENTLY IF NOT EXISTS sync_run_completed_at_ok ON sync_run (completed_at DESC) WHERE outcome = 'ok';  -- the currency read
CREATE INDEX CONCURRENTLY IF NOT EXISTS sync_run_started_at ON sync_run (started_at DESC);  -- the rate-limit gate
```

`zone_pkey` serves the upsert's conflict target in Q5 and the resolution of zone ids held in a stored plan. `zone_geom_gist` serves **both** Q1 and Q2, but not in the way first predicted. Q1's `ST_DWithin` containment is an index scan on it. Q2's inner side is measured by the `migrations` job as bitmap index scans on it plus a top-N sort on `<->`, not as nearest-neighbour ordering off the index ([run 39342690126](https://github.com/Caisesiume/TurfGPS/actions/runs/39342690126)); re-measuring Q2 at a real corridor's candidate count is #221's. `plan_expires_at_idx` serves Q3's predicate and Q4's sweep.

**Four indexes are deliberately not created**, and the reasoning is recorded because each looks obviously useful:

* **No index on `region_id`, `area_id`, `region_country` or `type_id`.** No query shape reads them as a predicate. `type_id` is the tempting one, since the cost model consumes it — but it consumes it for rows Q1 has already selected, which makes it a projection. An unused index is not free: it is paid for on every one of the roughly 96,000 rows a monthly full sync writes, and on every zone the feed adds, forever.
* **No index on `total_takeovers` or `date_created`.** The takeover rate is computed across a corridor result set, never looked up by rate.
* **No BRIN.** BRIN requires physical correlation between value and page order. The sync writes in the API's response order, which is neither spatial nor temporal, and updated rows land wherever there is free space. BRIN would not fail; it would degrade to a full scan while still appearing in `EXPLAIN`, which is the worse outcome.
* **No SP-GiST.** Its point opclasses cover `geometry`, not `geography`. Adopting it means adopting a planar type and reintroducing the projection problem the previous section rejected.

**The index with no cell size.** GiST over `geography(Point, 4326)` has no grid resolution, no cell size, no precision or bits parameter. It derives its bounding boxes from the geometries themselves; there is nothing to tune and therefore nothing to tune wrongly. That is not a minor convenience on this surface, it is a selection criterion. The deleted prototype's `2dsphere` index carried a version parameter, and MongoDB's legacy `2d` index carries `bits` — a precision knob whose wrong value degrades results rather than raising. The ad-hoc grid used to produce the measurements *in this very section* needed a cell size of 0.02° chosen by hand, and chosen badly it would have returned wrong neighbour counts without complaining once. BRIN carries `pages_per_range`. **On a surface that has already produced one silent geospatial defect, prefer the component with the fewest settings that can be quietly wrong** — the same argument that made `geom` a generated column.

**Little of this is proved.** `CREATE INDEX` succeeding proves nothing; only `EXPLAIN` on the real query shape counts. A database exists to run it against — the `migrations` job applies and verifies 0001 on a throwaway PostGIS — but `EXPLAIN` is asserted there for Q1 and Q2 alone, and Q2 at five candidates (#221). See *§ What is unproven*, item 1. It is the most important admission in this section.

### The sync write path

The sync is a scheduled worker, never anything on a request path, for the reason *§ Retrieving zones* gives: the limit of one request per 30 minutes keeps the all-zones fetch off any request path regardless of how fast the transfer is. What follows is how the monthly full sync writes.

**Stage, assert, merge — in that order, with one transaction for the merge.**

```sql
CREATE UNLOGGED TABLE IF NOT EXISTS zone_incoming (
    id integer, name text, latitude double precision, longitude double precision,
    date_created timestamptz, total_takeovers integer,
    takeover_points smallint, points_per_hour smallint, type_id smallint,
    region_id smallint, region_name text, region_country text,
    area_id integer, area_name text
);
```

`UNLOGGED` because the staging table is rebuilt from the API on every run: 154,845 rows loaded by binary `COPY` generate no WAL, and losing the table to a crash costs nothing. It is truncated, loaded, and then asserted against **before** anything touches `zone`:

* the row count is within a floor of the current table's count — a truncated response must not be merged at all;
* no duplicate ids;
* every latitude within [−90, 90] and every longitude within [−180, 180];
* **no `date_created` later than the sync's own start instant** — the constraint that could not be a `CHECK`, checked here instead, where it can be.

Then the merge:

```sql
INSERT INTO zone (id, name, latitude, longitude, date_created, total_takeovers,
                  takeover_points, points_per_hour, type_id, region_id,
                  region_name, region_country, area_id, area_name,
                  first_seen_at, last_changed_at)
SELECT i.*, $ts, $ts FROM zone_incoming i
ON CONFLICT (id) DO UPDATE SET
       name            = excluded.name,
       latitude        = excluded.latitude,
       longitude       = excluded.longitude,
       date_created    = excluded.date_created,
       total_takeovers = excluded.total_takeovers,
       takeover_points = excluded.takeover_points,
       points_per_hour = excluded.points_per_hour,
       type_id         = excluded.type_id,
       region_id       = excluded.region_id,
       region_name     = excluded.region_name,
       region_country  = excluded.region_country,
       area_id         = excluded.area_id,
       area_name       = excluded.area_name,
       last_changed_at = excluded.last_changed_at
WHERE  zone.name            IS DISTINCT FROM excluded.name
   OR  zone.latitude        IS DISTINCT FROM excluded.latitude
   OR  zone.longitude       IS DISTINCT FROM excluded.longitude
   OR  zone.date_created    IS DISTINCT FROM excluded.date_created
   OR  zone.total_takeovers IS DISTINCT FROM excluded.total_takeovers
   OR  zone.takeover_points IS DISTINCT FROM excluded.takeover_points
   OR  zone.points_per_hour IS DISTINCT FROM excluded.points_per_hour
   OR  zone.type_id         IS DISTINCT FROM excluded.type_id
   OR  zone.region_id       IS DISTINCT FROM excluded.region_id
   OR  zone.region_name     IS DISTINCT FROM excluded.region_name
   OR  zone.region_country  IS DISTINCT FROM excluded.region_country
   OR  zone.area_id         IS DISTINCT FROM excluded.area_id
   OR  zone.area_name       IS DISTINCT FROM excluded.area_name;
```

Four properties of that statement are load-bearing.

**`first_seen_at` is absent from the `SET` list.** It is written on insert and never again. It is not the same thing as `date_created`, which is Turf's and — as *§ Retrieving zones* records — mutable.

**Every field is refreshed, including the ones that look constant.** *§ Retrieving zones* establishes this for `date_created`, mutated on exactly one id in 138,830 over nineteen months. The measurement extends further: over the same 18.92 months, **1,034 zones changed coordinates** (0.745%), of which 1,008 moved more than a metre, 267 more than 100 m, 23 more than a kilometre — and one, id `564254` (`HyrcanianWood`), **moved 809 km under the same id**. `name` changed on 521, `type` appeared or vanished on 206, `area_id` changed on 11, `type_id` on 6, `region_id` on 1. A write path that skips fields it assumes constant carries all of these as silent staleness, and the coordinate ones as silent spatial error.

**`IS DISTINCT FROM` rather than `<>`, and this is not pedantry.** `type_id`, `region_country`, `area_id` and `area_name` are nullable, and `<>` yields `NULL` — not true — when either side is `NULL`, so an update that should fire silently does not. The measurement says what that costs: `type` **appeared or vanished on 206 ids** in nineteen months. With `<>`, every one of those 206 rows keeps a stale `type_id` forever.

**The `WHERE` on the `DO UPDATE` is what keeps the sync to changed rows.** At the reference instant the corpus sustains 1,406,301 takeovers per month, about 1,926 an hour. Modelled as independent arrivals, the expected number of *distinct* zones whose `totalTakeovers` changes is **941 in thirty minutes (0.61% of the table)** and **1,840 in an hour (1.19%)**; over 24 hours it is 24,242 (15.66%), over a month **about 96,000 (62%)**, and over the full nineteen months between dumps 92.61% of common ids changed. Writing only changed rows makes the monthly full sync write on the order of 96,000 rows, plus any the points change alone touches, and a feed run only the zones it brings. Writing every row makes every full sync 154,845.

**A single transaction is also the whole answer to tolerating a mid-refresh read.** Under MVCC no reader can observe a partial merge: Q1 and Q2 see either the state before the sync or the state after it, never a mixture. The merge takes `ROW EXCLUSIVE`, which does not block readers. Staleness remains — a product fact, bounded under *§ Retrieving zones* — but *partial* state is not something a query has to defend against, provided the sync never splits its merge into batches. It must not.

**Sync bookkeeping** is a table rather than log lines, because the questions asked of it are queries:

```sql
CREATE TABLE IF NOT EXISTS sync_run (
    id             bigserial   PRIMARY KEY,
    started_at     timestamptz NOT NULL,
    completed_at   timestamptz,
    outcome        text        NOT NULL,   -- running | ok | http_error | assertion_failed | aborted
    http_status    smallint,
    response_bytes bigint,
    zones_received integer,
    rows_inserted  integer,
    rows_updated   integer,
    rows_unchanged integer,
    absent_count   integer,
    absent_ids     integer[]
);
```

`running` is the one non-terminal value: the row is inserted carrying it when a run starts, so a run killed part-way leaves a trace rather than looking like a run that never happened.

`completed_at` is what `last_changed_at` on a zone row is stamped with, so every changed row is attributable to a run. Two figures are worth watching from the first day: `rows_updated` far above the modelled month's ~96,000 means the change-detection `WHERE` has stopped discriminating, and `zones_received` falling means a truncated response — the failure the staging assertions exist to catch.

There is deliberately **no `last_seen_at` column on the zone row.** Writing it would rewrite all 154,845 rows on every full sync — roughly 23 MB of dead tuples per run, against a 22 MB table — to record a fact true of essentially every row. Absence is recorded on the run instead, which is the next section.

### Absence is recorded and never acted on

An id present in the table and missing from the response is computed on every run, recorded in `sync_run.absent_ids`, and **nothing is deleted on the strength of it.**

The measurement is the argument. Of the **138,830** ids in the January 2025 dump, **zero** are missing from the August 2026 response; 16,015 ids were added. **Zone deletion has never been observed in nineteen months.** Against that, the cost of getting it wrong is unbounded in one direction: *§ Retrieving zones* records an earlier observation of a download that stopped at roughly 82,000 zones. Under a delete-on-absence rule, merging that response removes about 47% of the table in one transaction — and the next scheduled full sync that could repair it is a month away, because the schedule does not care that the last response was broken.

The asymmetry decides it. The condition a delete rule handles has never occurred; the condition it creates is a half-empty zone table on a request path. Absence is a **signal to a human**, surfaced through `sync_run.absent_count`, and never an instruction to the write path. If deletion is one day observed, `absent_ids` is the evidence that says so, and the rule can be revisited with data rather than with caution.

### Migrating against a running sync

Once the table is live, the zone feed may write to it every twenty minutes and the full sync holds a large write transaction over it monthly, and a migration has to be written around that. `postgis-migration-protocol` governs; four points are specific to this table.

**Take a `lock_timeout` before any `ALTER TABLE`.** `ALTER TABLE` needs `ACCESS EXCLUSIVE`, and a *queued* `ACCESS EXCLUSIVE` request blocks every reader behind it — including Q1 on the request path. Waiting behind a sync therefore stalls the product, not merely the migration. `SET lock_timeout = '2s'` and retry; never wait.

**Better than timing it, serialise against it.** The sync's schedule is the system's own, so both the sync and the migration take a `pg_advisory_lock` on a well-known key. That turns *hope it is idle* into a guarantee, and it costs one line in each.

**`CREATE INDEX CONCURRENTLY`, always, and name the failure in the rollback.** It cannot run inside a transaction block, so each index is its own migration step; and a failed concurrent build leaves an `INVALID` index behind that must be dropped explicitly. That drop belongs in the documented rollback, not in the operator's memory.

**Adding a `CHECK` is two steps.** `ADD CONSTRAINT ... NOT VALID`, then `VALIDATE CONSTRAINT` in a separate transaction — validation takes only `SHARE UPDATE EXCLUSIVE` and does not block the sync's writes.

And the one that argues for settling all of this now: **adding a `STORED` generated column rewrites the whole table under `ACCESS EXCLUSIVE`.** On 154,845 rows that is seconds rather than minutes, but it is a full rewrite holding the strongest lock in the system, scheduled against a feed that runs every twenty minutes. In migration 001 there is no data, no sync, and no lock to contend with. Getting `geom` right in the first migration costs nothing; adding it in the fourth costs a rewrite and a maintenance window.

### The plan table

```sql
CREATE TABLE IF NOT EXISTS plan (
    code            text        PRIMARY KEY,
    created_at      timestamptz NOT NULL DEFAULT now(),
    last_opened_at  timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    hard_expires_at timestamptz NOT NULL,
    schema_version  integer     NOT NULL,
    payload         jsonb       NOT NULL,

    CONSTRAINT plan_ceiling_binds CHECK (expires_at <= hard_expires_at),
    CONSTRAINT plan_no_username   CHECK (
            NOT jsonb_exists(payload, 'username')
        AND NOT jsonb_exists(payload, 'turfUsername')
    )
);
```

The two clocks in *§ Persistence and cross-device transfer* map onto two columns. `expires_at` is the rolling ninety days, reset on every open per *DESIGN.md § Returning to a stored plan*. `hard_expires_at` is the **ratified twelve-month ceiling from creation**, and nothing resets it.

**`CHECK (expires_at <= hard_expires_at)` is what makes the ceiling unforgettable**, and it has a pleasant side effect: because `expires_at` can never exceed the ceiling, the sweep needs one predicate rather than two.

```sql
DELETE FROM plan WHERE expires_at <= now();
```

A reopen computes `expires_at = LEAST(now() + interval '90 days', hard_expires_at)`, and the constraint rejects it if it does not.

**The ceiling cannot be a generated column, and this is worth recording because it is the first thing anyone will try.** `timestamptz + interval` is `STABLE`, not `IMMUTABLE` — month and day arithmetic on a `timestamptz` depends on the session time zone — so neither `GENERATED ALWAYS AS (created_at + interval '12 months') STORED` nor a `CHECK` phrased in those terms is legal. The enforcement is therefore **column-level privileges**:

```sql
REVOKE UPDATE (created_at, hard_expires_at) ON plan FROM app_role;
GRANT  UPDATE (last_opened_at, expires_at)  ON plan TO   app_role;
```

The reopen path only ever needs to write those two columns. The ceiling is then enforced by the grant rather than by application discipline, which is the only version of it that survives a refactor.

**`payload` is `jsonb` rather than a compressed `bytea`,** and the trade is real. Nothing queries inside the payload, so `bytea` would be smaller and faster. `jsonb` is chosen because the format *will* change within a plan's own lifetime, and `schema_version` plus a store that can read its own rows makes a format migration a query. TOAST compresses it in any case. The ceiling bounds the problem to twelve months of format history, which is exactly the amount of backward compatibility the store must carry.

Sizing is estimated rather than measured, because the plan format does not exist. The candidate counts are measured: 156 for a short city plan at 1 km half-width, 8,874 for Stockholm → Göteborg at 15 km. At 200–400 bytes of stored classification and cost per candidate that is **0.03 MB to 3.39 MB uncompressed per plan**, before TOAST. The figure that matters operationally is that multiplied by a year of plan creation, and it is why the twelve-month ceiling has a storage argument as well as a privacy one.

### Personal data

*§ Persistence and cross-device transfer* now states that a plan holding coordinates and zone identifiers is **not** free of personal data, and this section agrees with it rather than re-arguing it. The origin the user typed is frequently their home; it cannot be designed out, because the product cannot plan a route from an origin it does not know. What the schema can do is three things.

**Bound retention, and make the bound unbypassable.** Ninety days rolling and twelve months absolute, enforced by `plan_ceiling_binds` and the column grant above rather than by a code path someone can forget.

**Keep the separable part out.** The Turf username is the one piece of identity that need not be stored, and *§ Persistence and cross-device transfer* recommends omitting it. There is no column for it, and `plan_no_username` refuses a payload carrying it at the top level. That constraint's limit is stated honestly: `jsonb_exists` tests top-level keys only, so a nested `username` passes it. It is a tripwire against the obvious mistake, not a proof of absence, and it should be described that way rather than relied upon.

**Name the part the schema does not decide.** The code is a plan's only credential, and a plan holds a dwelling coordinate. Length, alphabet and entropy are a security decision rather than a schema one — the schema records only that the column is `text`, and that the decision is outstanding and belongs to review. A short code that is both memorable and the sole access control is an enumeration target, and rate limiting on Q3 is part of the same answer.

### Round rollover

**For the zone table, round rollover is a non-event — and that is a property to preserve deliberately, not a happy accident.** It holds because nothing round-scoped is stored: the sync stores neither `currentOwner` nor `dateLastTaken` from `GET /v7/zones/all`. No column exists for either, and the set-equality test guards the schema. Round boundaries therefore need no invalidation, no cache flush, and no rollover job on this surface.

The user's held-zone list is round-scoped and is deliberately **not** in the database at all: *§ The user's held zones are already known* establishes that one call to `POST /v7/users` answers the ownership question for every zone in a route, and that no cache is required. Nothing to expire.

**The one place a rollover bug could still be introduced is the stored plan,** and it is worth saying before someone does. A plan that recorded *you own this zone* would be true for one round and wrong afterwards. Plans are long-lived by design — ninety days rolling, twelve months absolute — and Turf rounds are far shorter, so a plan near its ceiling spans on the order of a dozen rounds and anything round-scoped inside it is wrong for most of its life. **The plan payload therefore stores no ownership**, and the indicator is recomputed at review time from the live `zones` array on every open.

*§ Volatile and optional fields* notes that the floor of `dateLastTaken` reveals the current round's start date, derivable from the data rather than from a calendar. The sync does not supply it — neither field is in the all-zones response, and the zone feed's `dateLastTaken` has no column to land in — so if the round start is ever needed it comes from `POST /v7/zones`, and it is not stored by this schema.

### Volume

Volume is not a risk on the zone surface, and the figures are worth having so that nobody designs as though it were.

**The zone table today.** 154,845 rows. The wire form is 43,260,217 bytes, 279.4 bytes per zone, per *§ Retrieving zones*. Estimated on disk from column widths: roughly **150 bytes a heap row, about 23 MB**; the GiST index on geography at typical overhead, **6–9 MB**; the primary key, about **3.5 MB**. **Order 35 MB in total** — small enough to sit entirely in shared buffers on any machine that would run this at all, which is what makes Q1's cost a question about index selectivity rather than about I/O.

**Growth.** 16,015 ids were added between 4 January 2025 and the reference instant — 18.92 months, about **846 a month**, roughly 10,000 a year. Yearly creation across the corpus's history runs from 1,091 in 2010 to 23,239 in 2021, so the rate varies by a factor of twenty; but even at the historical peak the table takes years to double. Nothing here needs partitioning.

**Churn and vacuum.** With change-only writes, about 96,000 dead row versions per monthly full sync against a 154,845-row table, and few from the feed, whose items are new zones. Autovacuum's default scale factor triggers at about 31,000 dead tuples, so the table wants vacuuming after each full sync and gets it. Coordinate changes are rare enough — 1,034 in nineteen months — that almost every update leaves the indexed column untouched and is HOT-eligible given free space on the page, which argues for a `fillfactor` below 100. No value has been chosen; see *§ What is unproven*, item 8.

**Plans are the surface where volume could actually hurt**, and it is unknowable today because usage is unknown. What *is* knowable is the bound: with the ceiling, the store holds at most twelve months of plan creation regardless of how often anything is opened. At 0.03–3.39 MB a plan uncompressed, ten thousand plans a year is single-digit gigabytes at the low end and tens of gigabytes at the high end. That range is wide because the per-candidate size is invented, and narrowing it is a measurement to take as soon as the plan format exists.

### What is unproven

Ten things. The first is the one that matters most, and it disqualifies this section from being anything but a proposal.

1. **`EXPLAIN` evidence exists for Q1 and Q2, and for nothing else here.** CI's `migrations` job prints and asserts `EXPLAIN (ANALYZE, BUFFERS)` for both against a full-scale synthetic copy weighted by the real zone density, and both read `zone` through `zone_geom_gist` ([run 39175618183](https://github.com/Caisesiume/TurfGPS/actions/runs/39175618183)). Every other index claim above is a prediction, and the rule this project works to is that `CREATE INDEX` succeeding proves nothing — only `EXPLAIN` on the real query shape counts. **The first migration's acceptance must include `EXPLAIN (ANALYZE, BUFFERS)` output for Q1 and Q2 against a loaded copy; Q3's is owed by the migration that creates `plan`**, and until it does, the index set is unverified. A corridor query falling back to a sequential scan over 154,845 rows is the difference between a product and a timeout, and nothing here rules it out.
2. **The generated column's expression is accepted as `STORED` on the versions CI runs, and only there.** PostgreSQL requires it be `IMMUTABLE`, and `ST_SetSRID(ST_MakePoint(...), 4326)::geography` composes three PostGIS functions plus a cast. PostGIS marks them immutable, and the `migrations` job applies 0001 and verifies `zone.geom` as a `STORED` generated column on PostgreSQL 17.11 with PostGIS 3.6.4 ([run 39342690126](https://github.com/Caisesiume/TurfGPS/actions/runs/39342690126)). If a deployed version rejects it, the axis order moves back into the write path and the three-assertion guard stops being a backstop and becomes the only defence.
3. **KNN ordering on `geography` is assumed exact.** `ORDER BY geom <-> $point` returns true distance ordering on geography in PostGIS 2.2 and later; on older versions `<->` returns a bounding-box measure, and *the nearest 100* would be nearest-ish — silently, and plausibly. The PostGIS version is not chosen anywhere in this document, and Q2's correctness depends on it.
4. **The plan payload size is estimated, not measured.** The candidate counts are real — 156 to 8,874 across the measured routes — but the bytes per candidate are invented, because the plan format does not exist. Every storage figure for plans moves linearly with that guess.
5. **Sync churn is modelled, not observed.** The ~96,000-per-month figure, like the 941-per-half-hour and 1,840-per-hour ones, is a Poisson expectation derived from lifetime rates, which assume takeovers arrive uniformly in time. They do not — Turf is played in daylight and at weekends — and the monthly points change adds rows the model does not count. The first full sync's `rows_updated` is the measurement, and the write path must be sized against it rather than against these numbers.
6. **Whether a 25 km neighbourhood is ever entirely zero-activity remains inferred.** *CalculationSpecification.md § The activity baseline* records this and the schema inherits it. The query that would settle it is Q2 against a copy holding the real zone data, and no such copy exists; CI runs Q2 only against a synthetic copy (item 1).
7. **The corridor half-width is chosen, but its row counts are measured only to 15 km.** *CalculationSpecification.md § Bounding the candidate set* sets it: a 1 km floor, growing with the user's spare time beyond the A→B drive time from TurfGPS's own routing engine (Valhalla, *§ D3*), capped at 50 km. The Owner's reason for the cap: "It wouldn't be a large selection, since the routes will be prioritizing attribute zones, so there will be significantly less zones than the total number" (#20, 20 October 2026). Measured results span 156 rows at 1 km to 8,874 at 15 km, a factor of 57; none is measured at the cap. The index's usefulness does not depend on the choice; the row counts the rest of the pipeline must absorb depend on it entirely.
8. **The row-size and index-size estimates are arithmetic, not `pg_total_relation_size`.** About 150 bytes a row and about 35 MB in total are computed from column widths and typical GiST overhead. Real figures depend on alignment, fillfactor and TOAST decisions that have not been tested — and no `fillfactor` has been chosen for `zone`, though the HOT-update argument above says one below 100 is wanted.
9. **No autovacuum settings have been tested against this write pattern.** The vacuum estimate assumes defaults and the modelled churn, and both may be wrong. A table that bloats under a feed writing every twenty minutes and a monthly full sync updating most of its rows fails slowly and quietly, which is the hardest kind to notice.
10. **The plan code's entropy is unspecified, and the store is the only thing behind it.** The code is the sole credential for an object containing a dwelling coordinate. Choosing its length and alphabet is a security decision that belongs to review rather than to this section; it is recorded here so that it is an open item and not an oversight.

### What this section does not cover

**OSM-derived features have their own design and review.** See *The access-marking tables* below for access restrictions and stopping road evidence. Later spatial tables share the same convention of `geography`, SRID 4326 written explicitly, and the same three-assertion coordinate guard.

Elevation observations have their own block store under D6. Connection pooling, roles beyond `app_role` and database backup, restore and retention remain outside this schema discussion.

And finally, this is a design and not a migration. **The DDL is written next, and it is its own reviewable item** — idempotent, with a documented rollback, applied by nobody without explicit human authorisation, against a database that does not yet exist.

---

## The access-marking tables

The first of the OSM-derived feature tables of *§ D4*, and the only one designed so far: where the system reads whether a way, a barrier or an area is marked private or access-restricted, and how every car leg is checked against it. The decision is `docs/adr/ADR-0008-access-marking-table.md` (#248). The rule it reads is not owned here: what is marked is `FR-125` to `FR-128` with `DECISIONS.md § RD-059`, `RD-060`, `RD-062` and `RD-063`, and the Owner's tag decisions `RD-064`, `RD-065` and `RD-066`. This section spells the rule once, as the function that computes it, and where the two differ the records govern and the function is the defect.

The migration, the loader and the check are #255's: `migrations/0003_access_markings.sql`, applied so far only to CI's throwaway instances; `turfgps load-access-markings`; and the migration's `access_crossings`, which the planner reaches through `internal/accessstore`. What they do not yet build, `FR-126`'s run (#248) and the stopping-position check (#256), is a **proposal**, as *§ The schema* was. The section keeps the convention *§ What this section does not cover* fixed for every spatial table: `geography`, SRID 4326 written explicitly, and a coordinate guard asserting a known distance.

### What the tables hold

**Three feature tables, two joins, site membership and a load record.** The loader reads four keys (RD-059) and their `:forward` and `:backward` forms, together **the twelve access keys**. It keeps keyed features even when permissive. A marked site can also supply a marking to a way or area with no keys of its own.

| Table | One row per | Columns beyond the keys |
|---|---|---|
| `access_way` | OSM way carrying access keys or marked through a site | `way_id bigint` primary key · `geom geography(LineString, 4326)` · `nodes bigint[]`, the way's node ids in order · `marked boolean`, generated |
| `access_barrier` | OSM node carrying any of the twelve access keys, with a `barrier` key of any value or none | `node_id bigint` primary key · `barrier text`, null where the node carries none · `geom geography(Point, 4326)` · `marked boolean`, generated |
| `access_barrier_way` | pair of such a barrier and a way referencing it | `node_id`, `way_id`; primary key `(way_id, node_id)`. Every referencing way, in `access_way` or not |
| `access_way_exit` | node of a marked way where a highway way not marked meets it | `way_id`, `node_id`; primary key `(way_id, node_id)` |
| `access_area` | area feature carrying access keys or marked through a site | `osm_type char(1)` and `osm_id bigint`, the primary key · `geom geography(MultiPolygon, 4326)` · `marked boolean`, generated |
| `access_site_member` | retained direct membership of a marked site | primary key `(site_id, osm_type, osm_id)`, with `n`, `w`, `r` for node, way, relation · `site_keys text[]`, `member_keys text[]` · `has_perimeter` · `parking` |
| `osm_extract_load` | load of an extract | `extract_sha256` · `classification_revision text`, the access rules used for the load (`NULL` for legacy loads, `migrations/0007_access_classification.sql`) · the extract's own timestamp where its header carries one · `loaded_at` · each table's row count, and the count of features in the extract that table takes, for `access_way` the ways whose line was built and for `access_area` the areas drawn, including retained rings (`FR-146`) · `areas_skipped` and `ways_skipped`, the features the load skipped (ADR-0009, `migrations/0005_access_load_skips.sql`) · `site_member_rows` (null before site support) and `site_members_skipped` (additional skips only), migration 0013 · `current boolean`, true on exactly one row |

**Pedestrian ways (#419).** Migration 0010 adds `pedestrian_way`, keyed by
OSM way ID. The third file pass stages the highway value and every tag
with a foot, access or surface component, including qualified and malformed
spellings. Ways without a speed or permission tag still need a
row. The loader publishes these batches in the guarded swap. An access-only
load clears them. Each trace uses a single query that checks the current
publication ID, digest and classification revision. A missing row on that
publication remains unchecked. The planner classifies the raw permissions
in visit order under RD-103. Each visit can also report a plain surface
tag (#435). Any additional surface key withholds that observation.
Older imports lack the plain tag and require reloading for this evidence.
The tag alone cannot verify continuous material coverage, clear a gate
or area, establish a grade or price a walk.

**Stopping ways (#399).** `stopping_way` is separate from the marking tables.
Its primary key is the resolved OSM way ID. A way with a highway key and
a base, forward or backward speed key contributes its highway, motorroad,
expressway and maxspeed tag families, including all qualifiers, as JSONB.
This includes roads without access keys. For `highway=service`, imports
from #403 also preserve the service, parking, stopping, amenity, access,
vehicle, motor_vehicle and motorcar tag families on the same way. These
are raw observations. They neither establish a stopping place nor replace
the route and feature restriction checks. Older imports lack these fields.
Missing tags cannot prove that a restriction is absent.

**Shared parking nodes (#276).** Migration 0014 adds nullable JSONB
`stopping_way.parking_nodes`. SQL NULL means unchecked legacy data, and
`[]` means the loader found no parking nodes on that way. The loader retains
`amenity=parking` nodes and follows actual node references on highways.
When speed evidence is missing, a shared node still prevents a generic
service stop at the same point on another visit. The road remains ineligible
for a suggested stop. Conflicting duplicate tags on nodes, ways or relations
abort the load. Site discovery checks for conflicts before filtering by type,
since a repeated type key could hide a restricted site.
Each entry holds a positive signed 64-bit integer `id` (never converted
through floating point), exact OSM `latitude` and `longitude`, and a boolean
`restricted` for the node's own marking. The publication transaction includes
restricted nodes so a rejected point cannot become a generic service stop.

Under the [Owner's decision](https://github.com/Caisesiume/TurfGPS/issues/276#issuecomment-8169506543),
discovery binds the parking node and driving way before car correlation.
The checked route vertex, OSM point and resolved car stop must coincide
exactly on that way. A marked road, a restricted node or conflicting road
tags rule out the stop. Road class, speed, access, walking, ground and time
checks still apply. Keep “We’re unsure whether you can stop here.”

Migration 0009 records `service_tags_revision` on the publication.
Revisions 1 and 2 supply the service-road access check using the existing
`access_feature_marked` rule. Revision 2 also preserves the bridge, tunnel,
covered, indoor, location, cutting, embankment, layer, level and ele tag
families on service ways, including blank values and qualifiers (#409).
Only revision 2 establishes absence of those tags for RD-101. The ground
provider still has to examine surrounding structures, terrain, mapped
surface coverage and barriers independently. The generic case requires the exact same
OSM way and no subtype, amenity, parking or stopping tag family. A shared
node can support a pedestrian connection but cannot transfer the stop to
another driving way. More
specific features need their own interpretation. A lower confidence label
and a per-stop disclosure accompany an otherwise eligible generic stop
(RD-100). The ordinary speed, road class and independent access checks remain.

The offline loader stages batches during the third digest-checked pass and
publishes them under the new load ID in the same transaction. The keyed
lookup checks the current ID, revision and file digest in one statement.
An older publication cannot vouch for a new one even with the same digest.
An access-only publication provides no stopping evidence. This does not
establish a stopping position, its restrictions or the connection to a zone.

The feature tables have twelve `text` columns for `motorcar`, `motor_vehicle`, `vehicle` and `access`, plain and in each direction. Absent keys are null. Barriers use the node’s own tags. Ways and areas use one effective set of values as described below.

**Which tags count is the Owner's reading, on #258** ([the decision](https://github.com/Caisesiume/TurfGPS/pull/258#issuecomment-6881987007)):

- **A node carrying a non-permissive value without a `barrier` key counts as a barrier.** `access_barrier` therefore takes every node carrying the keys, and its `marked` does not read `barrier`.
- **A `:forward` or `:backward` key governs its own direction**, and until the check can tell which direction a leg runs a way in, **a feature marked in either direction is marked in both.** A directional key adds markings and lifts none (`RD-066`, below).
- **A `:conditional` key is ignored** — `motor_vehicle:conditional` and `motor_vehicle:forward:conditional` alike: the loader reads no `:conditional` form of an access key, so a conditional value neither marks a feature nor lifts its marking, and only the unconditional tags count until conditions can be evaluated.

**`marked` is a generated column, and the rule lives in one function.** `access_marked(motorcar, motor_vehicle, vehicle, access)` is an `IMMUTABLE` SQL function returning the reading `RD-063` gives: the first non-null of the four, in that order, governs, and the feature is marked unless that value is one of `yes`, `permissive`, `designated`, `public` and `allowed`. The column calls it three times and is true where any of the three calls is. The first call takes the plain keys alone, every directional form set aside: `access_marked(motorcar, motor_vehicle, vehicle, access)`. The second takes the forward forms alone: `access_marked(motorcar_forward, motor_vehicle_forward, vehicle_forward, access_forward)`. The third takes the `_backward` forms the same way. A directional form therefore only adds markings. That is the Owner's ruling on #259 ([`RD-066`](https://github.com/Caisesiume/TurfGPS/pull/259#issuecomment-6884145900)): a directional permission in both directions never lifts a plain marking, so `motor_vehicle=no` with `motor_vehicle:forward=yes` and `motor_vehicle:backward=yes` is marked. The directional calls are the Owner's decision on #258 ([N8](https://github.com/Caisesiume/TurfGPS/pull/258#issuecomment-6882566291), `RD-065`): direction specificity beats vehicle specificity. A non-permissive directional key therefore marks its direction even where a plain, more specific key permits. `motorcar=yes` with `motor_vehicle:backward=no` is marked backward, although the first call lets `motorcar=yes` govern. Among the directional forms of one direction the first non-null still governs, so `motorcar:backward=yes` with `motor_vehicle:backward=no` is unmarked, with or without `motorcar=yes` (`RD-065`'s second edge). With all four arguments null the function returns false, because a feature carrying none of the keys is unmarked. The comparison is exact, and fails closed: `Yes`, `yes;private` and `yes ` are values outside the set and mark the feature, because a value the rule does not name is a marking (`RD-062`). The reason for a generated column is the one *§ Geometry, SRID, and the coordinate guard* gives for `geom`: SQL checks the loader’s choice of effective keys and generates the stored marking. A change to the permissive set is therefore a migration, reviewed as a change to a safety rule.

**An area does not inherit its ways' permission.** `access_area.marked` uses the area’s effective keys; a way's keys never lift the marking of an area enclosing it (`RD-060`, `RD-063`). **`access_area` takes the features listed below, and the list is the rule** (#253; `RD-060` left the spelling to it), where the feature carries access keys or a marked site supplies the marking:

- every closed way without a `highway` key;
- every closed way tagged `area=yes`;
- every closed way whose `highway` value the OpenStreetMap wiki documents on areas and never on ways (`onWay = no`, `onArea = yes` on its `Tag:highway=` page): `rest_area`, `services`, `trailhead` and `turntable`, read on 16 November 2026 across the 300 most-used `highway` values in taginfo that have a wiki page;
- every `type=multipolygon` and every `type=boundary` relation. The wiki's `Relation:boundary` defines a boundary "in a similar manner as multipolygons".
- every closed way carrying a `highway` key and another tag documented on areas and never on ways, such as `amenity=parking` (`RD-088`, #302). The way keeps its `access_way` row. `area=no` removes nothing from the area set.

For this fifth kind, the [PR #315 query](https://github.com/Caisesiume/TurfGPS/pull/315) covers the 19 December 2026 Geofabrik extracts for all six countries in *§ D5*. It selects every distinct non-`highway` key–value pair on closed ways carrying `highway` and any of the twelve access keys. The loader matches only exact pairs from this population.

The 20 December 2026 English OpenStreetMap wiki reading starts with `Tag:<key>=<value>`. [If and only if that page is missing or redirects](https://github.com/Caisesiume/TurfGPS/issues/302#issuecomment-7884948825), use the original `Key:<key>` page and ignore the redirect target. The page used must explicitly state both `onWay = no` and `onArea = yes`. Blank fields do not count.

**A marked site marks its parts** (#303, FR-142, [DECISIONS.md](Requirements/DECISIONS.md) §§ RD-089, RD-090, RD-091 and RD-092).
The loader tests a `type=site` relation’s own keys by the same rule as a way.
An unmarked site contributes nothing. A marked site contributes its direct
ways as lines and its area members as areas under the list above. A closed
service road without an area tag or perimeter role remains a way. A closed perimeter way or drawable perimeter area relation marks the enclosed
area, so a leg on a non-member road inside it also crosses a marking.
The loader draws no hull and never follows a route, another site or any
other non-area relation through to its members.

- **Any** member in the role `perimeter` sets `has_perimeter` for the whole site,
  even if open, missing or skipped. The site’s keys apply to every member
  way and area, inside or outside. No member permission reopens one.
- Otherwise, for each of the twelve keys separately, use the member’s value
  when present and the site’s otherwise. Then apply the usual precedence.
  Member `motorcar=yes` can lift site `access=private`. Member `access=yes`
  cannot lift site `motorcar=private`, nor can two directional permissions
  lift a plain restriction.
- Evaluate each site separately. Use the feature’s own keys if independently
  marked, otherwise any one restrictive result, otherwise its own keys.
  SQL checks the resulting marking against the membership evidence.
  The writer checks required way and area rows separately. Only a verified
  empty drawing (`not_drawn`) excuses a missing area after staging.
  Both arrays retain all twelve original values, including nulls, even
  when a permission lifts the site’s marking.

**Parking evidence** (FR-143, RD-092). Membership never makes a node a
barrier. Its own keys still govern independently. The `parking` flag records
directly named parking points and areas even with `access=yes`. A parking
area can therefore be unmarked for driving and still be withheld from
offers. The store checks `access_site_member` for a parking member by OSM
type and ID against the candidate's current map publication. Only a
successful check can establish absence. A marked site naming the node
(`n`) vetoes the suggestion even on a warned leg.

Live discovery covers shared parking nodes and generic service roads.
Nearby points and parking polygons are outside the approved discovery
scope. Typed membership checks alone do not establish a stopping position.
Replacement and reserve selection, warned-leg routing (#300) and explicit
driver placement (#278) remain separate work. Accepting a zone grants no
access permission.

The safety review of PR #296 found that the original set missed `type=boundary` nature reserves marked `access=no`, and `highway=rest_area` ways marked `access=private` without `area=yes`. Narrowing the set is a change to a safety rule. **An area the loader cannot read whole or draw is reported** (`docs/adr/ADR-0009-unreadable-areas-are-skipped.md`, `DECISIONS.md § RD-094` and `§ RD-095`): the loader warns and counts the skip, retaining any rings that close for a relation carrying its own access keys (`FR-146`) (*§ Loading from the extract the tiles are built from*). Its keyed or site-marked ways are in `access_way` with their effective values wherever their line can be built, including a closed way skipped as an area.

**An area is every face its linework encloses, inner rings filled.** For polygon assembly the loader ignores ring roles and stages each member way's linework, and PostGIS draws the row's `geom`: it nodes the lines (`ST_UnaryUnion`), takes every face they enclose (`ST_Polygonize`) and unions the faces. A hole in a multipolygon is therefore inside its area, which can only refuse more legs: a leg reaching a hole crosses the area round it anyway, and a mis-tagged role cannot cut a hole that is not there. The planner checks detours around crossings (#292). For entered locations see *§ Runs at a marked area boundary (#293)*.

**Marked ways alone.** For a run confined to independently marked ways,
`access_way_exit` records real nodes where an unmarked highway joins a
marked way. The ordinary `Run` check measures the traced run and the
shortest path from the same placement over marked ways to an exit node.
Both use PostGIS geography lengths. This junction evidence alone cannot
establish where a road leaves a marked area.

### Runs at a marked area boundary (#293)

Under [RD-106](https://github.com/Caisesiume/TurfGPS/issues/293#issuecomment-8116566798),
a run from a location the user entered can end at the first geographic
boundary with proven unrestricted continuation, even between OSM nodes
on the same road. Overlapping areas, independent way markings and gates
still apply. Stock Valhalla supplies the traversal under ADR-0008. The
planner checks every answer against PostGIS, including retries.

**Publication.** Only `LoadFile` stages highway geometry from the verified
PBF, including ways without access keys. It copies node coordinates into
`pg_temp.run_node` and ordered highway node IDs into `pg_temp.run_road` in
bounded batches. The replacement transaction clears the previous graph,
inserts the load record and calls `public.publish_area_runs` with its ID.
Migration 0012 combines the staged roads with independently marked ways
and the marked areas drawn under the existing ADR-0009 skip rules.
A validation failure rolls back the replacement. Existing loads and
manual `Load` calls supply no area run proof.

`area_run_part` retains every segment of each way that touches a marked
area or is independently marked, plus the complete highway ways
incident at those ways' real nodes as exit evidence. Each row identifies
the load, way, one-based source segment and one-based part within it.
It retains the original OSM endpoint IDs and coordinates. Fractions
`lo` and `hi` locate the portion along that segment. `metres` measures
the portion by geography. `touch_lo` and `touch_hi` preserve area contacts
at either end, including isolated touches.

A portion is restricted if the way is independently `marked` or its
`areas` array contains any covering marked feature (for example, `w123`
or `r123`). Overlap counts once. A change of contributors inside the union
does not end the run. Only original endpoints connect by OSM node ID.
An interior cut joins adjacent portions of its own segment, even where
another road coincides with it. An exit needs positive unrestricted
highway length beyond the cut or node. A tangent or dead end cannot
establish one.

`area_run_unknown` flags known nodes incident to incomplete roads.
The loader also withholds a road if planar and geographic intersection
checks disagree on a marked area, either endpoint or any boundary segment.
The same check applies separately to the rounded route. A feature hit
alone cannot distinguish a single exit from a later entry into another
lobe of that same feature.
`area_run_publication` records the load ID, revision `RD-106` and counts
of parts and unknown nodes after validation. Any change to either graph
table invalidates the publication in the same transaction. `Store.AreaRun`
locks source and graph tables for reading in a repeatable-read transaction
and checks the current load, both revisions and publication. The planner
checks load and tile identity around the plan as described below.

**Run proof.** The store follows the outward trace from a unique placement
through one contiguous restricted prefix to the first clear stretch.
The actual traversal must witness the exit. It can do so within a single
engine edge. The store checks the rest of that edge for renewed contact
and reconciles the prefix with the original crossing observations.
A gate or area boundary seen on both sides of a real exit node can be the
same crossing if the outgoing road is proven clear beyond that node.
Proximity to an interior cut cannot establish that identity.

From the same placement, Dijkstra's algorithm searches restricted portions
in both directions, including branches off the trace. It starts with the
distances to both ends of the starting portion. The nearest proven exit
gives a lower bound regardless of driving direction. Both lengths use
PostGIS `ST_Length` on geography, including partial lengths. Ambiguous
placement, missing continuation, invalid lengths, no reachable exit or
an unknown branch that could shorten the bound leaves the run unproven.

`AreaRunMeasure` carries the `RunMeasure`, outward way IDs in travel order
(`Ways`) and indexes of fully justified observations (`Admitted`), including
barriers. An interior cut has no real exit node. `ErrNoLeastRun` admits
no area hit. If the only nearby area hit is on the first unmarked edge,
the ordinary check can still assess the preceding marked ways separately.
The area hit then remains subject to the transit check.

**Verification.** On disposable PostGIS compare
published partitions and exits with independently enumerated fixture
intervals. Check index use with `EXPLAIN`, rollback on lost rows and
refusal on mixed loads. With tiles from that extract, place an entered
point off centre on an untagged road inside overlapping polygons with
both exits between nodes. Assert the nearer cut passes on departure and
arrival in both source orientations, the farther fails, and a shorter
side branch changes the bound. Exercise a real node inside the overlap,
a marked way continuing beyond it, gates at and after the boundary,
a tangent, re-entry, ambiguous placement, no exit, transit and a
system-selected stop. Check that retries repeat the full proof.

### Loading from the extract the tiles are built from

**Site evidence travels with the load** (#303). Migration 0013 leaves `site_member_rows` null for old loads. A guarded file reload replaces `access_site_member` in the same transaction as the features and publishes its count, including zero. Neither a matching digest nor `RD-088` alone proves that the loader read sites. See [the upgrade procedure](DEPLOYMENT.md#the-tile-build).

**One file, two derivations, one act.** The loader reads the same `.osm.pbf` file `valhalla_build_tiles` reads, and the deployment's tile build (`DEPLOYMENT.md § The tile build`, #249) runs both from that file in one step. ADR-0008 names #25's tile build for this act; #249 supersedes that mention, and the ADR stands as written. The loader writes into staging tables and replaces the feature tables in one transaction, as the zone sync's merge does (*§ The sync write path*), and inserts the `osm_extract_load` row with the file's SHA-256 as `current`. The tile build records the same SHA-256 beside the tiles.

**The two cannot disagree silently, because the planner refuses to plan while they might.** A way absent from `access_way` is read as unmarked, which is true only if the tiles were built from the file the tables were loaded from: a way marked private in a newer extract and present in newer tiles would otherwise pass as public. The service therefore plans no journey while no `osm_extract_load` row is `current`, or while its SHA-256 differs from the tile set's — the same fail-closed shape as `FR-091`. **An identity the service cannot read is unknown, and unknown stops planning as a difference does:** a tile set's SHA-256 that is missing or unreadable, or that is not read from the tiles the running engine serves — tiles reloaded under a running engine, a record beside the tiles left from the last build — is a refusal, never a pass. `Plan` and `PlanLeg` check both PBF hashes at the start and before returning a result. Each check reads the current load's unique `osm_extract_load.id`, SHA-256 and classification revision in one query. The load ID and SHA-256 must match across checks. Any intervening reload, even of the same file or back to the original file, blocks the journey or leg. At both checks the planner also requires `RD-088` in the current load's `classification_revision` (#302). Even with matching PBF hashes, a missing column, a legacy `NULL` or a different revision blocks planning until a reload passes the skip guard and publishes `RD-088`.

**A feature lost on load fails the load, but for a feature the file does not hold whole, which is skipped.** The loader counts the features in the extract that each table takes and the rows each receives, and a feature taken that yields no row fails the load: the staging tables are dropped, nothing is swapped, and the previous load stays `current`, or none is. `osm2pgsql` skips such a feature without failing, as the safety review of #258 found, so the loader's own count, not the tool's exit status, is what catches it. **A feature the file does not hold whole is the exception** (ADR-0009, the Owner's decisions on PR #306, [the first](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7458594087) and [the second](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7458913950); `DECISIONS.md § RD-094` and `§ RD-095`, `FR-144`): an area the loader cannot read whole, as a multipolygon clipped at the extract's edge may be; an area read whole whose linework PostGIS draws nothing from (`not_drawn`); and a keyed or site-marked way whose geometry cannot be built, because it names a node the file does not hold (`missing_node`) or has fewer than two nodes (`too_few_nodes`). Each skip produces one warning per affected table, naming it and the reason, and no coordinate, so a closed way naming a node the file does not hold is warned of twice, as a way and as an area; and each is counted by reason in the summary the loader logs once the load is current (`areas_skipped`, `ways_skipped`, `site_members_skipped`), one per warning. The row check includes any retained area. Failing the load on these stopped five of the six countries of *§ D5* from loading ([the count](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7457647168)).

**A skipped relation can still mark an area** (`FR-146`, `DECISIONS.md § RD-096`). When `FR-144` passes over a `type=multipolygon` or `type=boundary` relation carrying any of the twelve access keys, the loader stores in `access_area` the area enclosed by rings that close among the member ways the file holds whole, with the relation's own access keys. It never joins unmatched ends. `FR-128` applies to ways within that area. If no ring closes or the relation is old-style, the relation contributes no area. In every case the relation still gets one warning and counts once in `areas_skipped`.

The routing engine builds no edge from a skipped way, so no leg built on tiles from the same file runs along it and the check by way id (*§ The route check*, step 3) loses nothing. That rests on Valhalla 3.9.1's behaviour, cited in ADR-0009 to its source and re-read on any upgrade: it drops a way of fewer than two nodes ([`pbfgraphparser.cc:2361`](https://github.com/valhalla/valhalla/blob/3.9.1/src/mjolnir/pbfgraphparser.cc#L2361-L2365)), builds no edge from a way any of whose nodes has no coordinate ([`graphbuilder.cc:241`](https://github.com/valhalla/valhalla/blob/3.9.1/src/mjolnir/graphbuilder.cc#L241-L255)), and drops a way tagged `area=yes` other than `highway=pedestrian` ([`graph.lua:926`](https://github.com/valhalla/valhalla/blob/3.9.1/lua/graph.lua#L926-L932)). Even so, a check by position does not see it, step 5's gap among them, and the run's network reads a `highway` way skipped as unmarked where it meets a marked one, which ends a least run sooner and can only refuse more. A barrier is a node the file holds with its coordinate and is never skipped: one on a skipped way keeps its row and its pair with the way.

**A missing or unreadable site member** (FR-144, RD-095 through RD-098).
Skip only the missing member or the affected form for a reason listed
here, even for a keyless member. Keep the rest of the site and any usable
line of a closed way skipped as an area. Warn once per skipped form with
site ID, member type and ID, and reason. Count it once under ways or areas
where applicable. Only additional skips, such as a missing member relation,
go into `site_members_skipped`. A present non-area relation is outside the
area rule. A missing row is never evidence of an empty drawing. Loss of
a required row, even for a keyless member, fails publication with site
and member identity and leaves the previous load unchanged.

**Only the reasons named here are skipped**: a feature the loader cannot read for any other reason fails the load (ADR-0009, D9). **And a load whose skip count jumps is not made current** (ADR-0009, D10, [the Owner's decision](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7490451704)): a load that skipped more features, areas, ways and additional site members together, than its predecessor did by more than the configured margin `TURFGPS_ACCESS_SKIP_MARGIN`, which has no default, fails and writes nothing, and while the margin is unset no load goes current once any load has been made current. The predecessor is the current load, or, where none is, the load most recently made current (`FR-145`, `DECISIONS.md § RD-097`); only the first load ever, into a load table holding no row, goes current whatever it skipped. Each load records its counts, `areas_skipped`, `ways_skipped` and `site_members_skipped`, for the next to compare. The deployment keeps the skips few by cutting the extract so that multipolygons are whole (#304; #249's tile build, `DEPLOYMENT.md § The tile build`). Neither table nor tiles is refreshed on a timer; a refresh is the deliberate act `DEPLOYMENT.md` already describes for the tiles.

**The tool is a Go reader over the PBF, `internal/osmpbf`, chosen on #255 over `osm2pgsql` with a flex style, and kept on #253 for areas.** `osm2pgsql` assembles multipolygon relations into area geometries, the hard part of `access_area`; here the reader decodes each relation's tags and members, and PostGIS assembles the geometry (*§ What the tables hold*), so the dependency buys nothing a reader on the standard library and one statement do not. The reader preserves the raw keys for site membership and selects effective keys for ways and areas. It resolves relations, ways and nodes in passes over the sorted PBF and holds each pass to the first pass's SHA-256. **An area it cannot take whole is skipped with a warning**, as *A feature lost on load* above says: a member way or node the file does not hold, an area relation naming a relation or no way, a member way of fewer than two nodes, linework whose ends do not pair into rings, and a closed way of fewer than three distinct nodes are each skipped, by the reasons `missing_way`, `missing_node`, `relation_member`, `no_way`, `degenerate_ring` and `ring_not_closed`; a node member is passed over, since it encloses nothing. **An old-style area relation is warned of the same way** (#301, `DECISIONS.md § RD-087`, whose interpretation `§ RD-093` supersedes with the rulings below, and ADR-0009, which turns each of #301's failures into a warning): a `type=multipolygon` or `type=boundary` relation carrying none of the twelve access keys and no key that defines a feature, one of whose member ways carries any of the twelve access keys, is not itself one of the areas of *§ What the tables hold*, and carries no `highway` key. The older tagging puts the feature's tags on such a relation's ways, so the loader reads the marking as a way's and the area the relation draws as no area at all; it warns of each such relation once, naming the first such member way, with the reason `old_style_marked_member`. A member way carrying `highway` is a road, and its marking stays a road's: it is in `access_way`, where the route reads it, and it does not make the relation old-style (the Owner's decision on [PR #306](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-6928965719), which settled relation 14945917 in Luleå, a snowmobile-ban multipolygon whose outer ways are a `highway=pedestrian` ice road tagged `motor_vehicle=no`). It warns too of an old-style area relation naming a member way the file does not hold, as one clipped at the extract's edge may, with the reason `missing_way`: the missing way cannot be checked, and it may be the one carrying the marking (the lead's ruling on [PR #306](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-6919465611)). And of an old-style area relation naming a relation as a member, as of one carrying a key, with the reason `relation_member`: the guard does not check the member relation's ways, and one of them may carry the marking. A relation with more than one reason is warned of once, by the first found. The keys that define a feature are the top-level keys of OpenStreetMap's wiki page `Top-level tag`, both its tables, for standalone and for dependent elements, as revision 2875567 lists them: fifty keys, `area:highway`, `building:part` and `piste:type` among them, held in `service/internal/accessload/read.go`. Any other key defines no feature, so `area=yes`, `layer`, `alt_name`, `old_name`, `wikidata`, a lifecycle form such as `disused:amenity` and a key the wiki lists nowhere leave a relation old-style and cannot hide the marking (the lead's ruling on PR #306, cycle 2). The list is a ceiling: adding a key makes fewer relations old-style and is a change to a safety rule, and removing one warns of more. The old-style guard ignores member roles and takes no member's tags as the area's. The writer then skips, with one warning each, the areas read whole that PostGIS draws nothing from (`not_drawn`), and checks that every area with drawable linework has a row.

The load is never on a request path and never touches `zone`, so *§ Migrating against a running sync* does not bind it; a migration on these tables still follows `postgis-migration-protocol`.

### The route check

Every car leg, before the planner accepts it:

1. **The route.** The `RoutingProvider` returns the leg's shape, as it does today. Its first vertex must lie within the end tolerance (*§ What is not decided*) of the location the leg leaves and its last within it of the location it reaches, at every location and not only a stopping position, or the leg is refused before anything else is read of it (#250). Every answer is held so: the first, each answer to avoidance, and each connection the warned leg's search asks for.
2. **Its ways.** The Valhalla adapter sends that shape to `trace_attributes` with `shape_match=edge_walk`, which the map-matching reference says is for "the shape from a prior Valhalla route", and asks for `edge.way_id`, `edge.begin_shape_index` and `edge.end_shape_index` (`docs/docs/api/map-matching.md` at 3.9.1, § Shape-matching parameters and § Edge items). A shape that does not match, an edge without a `way_id`, or a leg the trace does not cover end to end refuses the leg. The port returns the leg as edges, each a way id and its stretch of shape, so the check reads no Valhalla type.
3. **The markings it crosses, in one statement.** The planner passes the edges to the `AccessMarkings` port, whose PostGIS implementation takes them as rows of `(seq, way_id, shape)`. An edge is marked where its `way_id` is a marked `access_way`; where a marked `access_barrier` on that way, by `access_barrier_way`, lies within the barrier tolerance of its stretch of shape; or where its stretch of shape intersects a marked `access_area`, with no length or offsets returned for the area hit. A leg whose shape reaches a marked barrier counts as passing it, including a leg ending at one, which is `FR-127`'s case.
4. **The run.** `planner.checkRuns` reads outward from each location the user entered. For an area hit on the first edge, on the initial marked ways or on the first edge after them, it asks `AreaRun` to check the whole leg oriented from that end (*§ Runs at a marked area boundary (#293)*). At arrival it reverses the traversal and renumbers the hits. The planner checks placement, way order, crossing indexes and the length bound before mapping admitted hits back to the original leg. The restricted length must be positive and no greater than the least run, without tolerance. Two ends cannot split an edge or claim the same hit. A run of marked ways alone requires a following unmarked edge. A stop the system chose gets no run. Every crossing left outside the admitted runs counts as transit.
5. **The gap, at both ends.** A leg meets a stopping position at either end of its shape: its last point at the stop it arrives at, its first at the stop it leaves. It is short of that stop where that end of its shape lies farther from the position than the end tolerance (*§ What is not decided*), and `FR-127` makes the gap part of what is checked: the drivable connection joining the position to the leg's shape, since the driver closes the gap by driving it. That check is not yet designed, so until one is built and passes `FR-127`'s criteria, **a leg ending short of the stop it arrives at, or starting short of the stop it leaves, serves no stop**: that stop is not served, whoever chose it, and step 1 refuses the leg outright. A leg within the end tolerance at a stop has the segment between that end of its shape and the position checked by position, at each end where it serves one, since the segment has no way id: a marked barrier within the barrier tolerance of it, a marked `access_way` within the barrier tolerance of it, or a marked `access_area` it intersects refuses the leg.
6. **The ruling.** A leg with a crossing in transit is refused, and so is one whose run fails a bound or whose gap fails step 5. Refused means not produced, with one exception, **the warned leg** (`FR-129` to `FR-131`, `RD-067`, `RD-068`; #271): where both ends of the leg are locations the user entered and avoidance ends in the engine's answer that no route keeps off the places (*§ Avoiding, not only refusing*), the leg is produced, identified as warned, carrying no marking that a connection crossing nothing else avoids (`FR-130`), and naming every marked way and barrier on it, the run's included, as a stretch of its own shape (`FR-131`). Nothing else produces one: a leg one end of which is a stopping position the system chose is refused as before (`RD-068`'s first edge), and so is a leg whose run at an end the user entered is not admitted. Any area hit on a refused answer, even within an admitted run, rules out a warning from that search. For an area crossing in transit, the planner asks for a detour away from a point on each crossing edge and checks the full answer again (#292). That point can lie outside the polygon, so a failed search using it never justifies a warned leg. `FR-129`'s bound on the legs to a stop the system chose along a warned leg (`RD-079` to `RD-083`) is proposed in *§ Proving stops along a warned leg (#300)*. Until implemented, a crossing to such a stop remains refused. Otherwise there is no least-bad crossing (`FR-125`'s third criterion, as `RD-067` amends it): a leg is checked clean, or warned and named, or not produced.

**Only a built, checked leg's figures count.** A stop's cost, its ranking, the journey's stated time and the check against `CalculationSpecification.md § The absolute additional-time ceiling` read the time and distance of the leg that passed this check, and nothing else: never a `sources_to_targets` figure, which carries no path to check and may be for a connection through a marking, and never the figure of a leg before it was avoided. A matrix figure may propose which legs to build; it decides nothing a user is shown or held to.

**Why node ids are not the barrier check.** `trace_attributes` can return `edge.begin_osm_node_id` and `edge.end_osm_node_id`, but only "if available in the underlying graph data" (§ Edge items, line 249; § End node items, line 275). The tiles keep them only when built with `keep_osm_node_ids`, which defaults to false (`scripts/valhalla_build_config` at 3.9.1, lines 158 and 499), and only at graph nodes. A node becomes a graph node for being a barrier only where `lua/graph.lua` names its value, though one at a junction is a graph node regardless: as a gate `barrier=gate`, `yes`, `lift_gate`, `swing_gate` and `sliding_beam`, and as a bollard `bollard`, `block`, `kissing_gate`, `motorcycle_barrier`, `cycle_barrier`, `chain` and `bar`, and any node tagged `bollard=removable` (lines 2170–2182, the last at line 2180), with `sump_buster` (line 2185) and `toll_booth` and `border_control` (lines 2265–2268), each of which `src/mjolnir/pbfgraphparser.cc` makes a node of its own type (lines 2190–2218). Every other value — `height_restrictor`, `cattle_grid`, the walls `graph.lua` names at lines 2188–2190 — and a node with an access key and no `barrier` key, which counts as a barrier (*§ What the tables hold*), make none. The check is therefore by way and position, which holds for every barrier; node ids, where the tiles keep them, may corroborate it and never replace it.

### Proving stops along a warned leg (#300)

**Visits on the exact leg.** #271 proves a warning between user locations.
For a stop relying on that warning, first establish that the drive is the
leg the planner chose between those locations without stops. Two promoted
routes can reach the same vertex on the same exit way through different
gates. Only the no-stop choice supports this proof (AC12).

Within that leg, classification, selection and review bind a discovered
stop to the exact visit in drive order (#517). A second pass over the same
point on the same way cannot borrow the first pass's warning. Visiting
those vertices in order leaves every road traversal and barrier passage
unchanged.

**Pricing one stop without new traversal.** `DetourBase.DetourCost`
prices the change in driving time for one classified stop on one leg.
It checks arrival and departure separately with `PlanLeg`. A system stop
still gets no run and cannot cause a warning. Both calls can succeed
on a different, clear approach. On an ordinary warned leg, therefore,
check both drives together against the planner's no-stop choice. This
additional check cannot rescue a refused leg or replace the stop, gap,
entrance, publication or time checks. It grants no routing permission.

The optional `WarnedTrace` contract on markings takes the ordinary drive
first, then the drives through the stop in order, all on one access load.
Migration 0012's sealed `area_run_part` is sparse. It covers ways touching
marked areas, independently marked ways and incident highways retained
for exit checks. A gate alone does not ensure coverage. Withhold the
insertion if the source is unavailable or any match is missing or ambiguous.
Neither proximity nor a client-supplied route can supply the proof.

Keep one `SourceSpan` per matched `areaStep`, including repeated visits.
Use `WayID` and the original pair’s zero-based `Segment` (database
`seg` minus one). Keep positive node IDs `A,B` in source order and read
`GateA,GateB` from `access_barrier.marked`. The finite fractions `From,To`
in [0,1] refer to the full source segment, even within a clipped part.
Reverse travel decreases the fraction.

`sameWarnedDrive` splits both sides at the union of their exact span
endpoints on each source segment, without rounding or merging nearby
cuts. A stop may split a traversal, but the directed intervals must
still match in order. Even a short extra out-and-back fails.
Count a marked node shared at a join once per passage, retaining later
visits. Also reject a mismatch between the barrier IDs on the original
checked leg and those reached on its source trace. The displayed marks
cannot establish how many times a gate was crossed.
Charge every interval and gate to `withinWarnedBound`. The rows
prove neither public reachability nor legal turns or parking exemptions.

**Parking outlines (#300, AC13–17).** Migration 0016 stores independent
geometry in `public.parking_area`, keyed by `(load_id, osm_type, osm_id)`
with a GiST index on `geom geometry(MultiPolygon,4326)`. The full file
loader retains complete, supported surface `amenity=parking` ways and
multipolygons, including unrestricted lots. It preserves holes and separate
components. It withholds ambiguous members, direct site members, marked
features and unsupported tags such as level or structure qualifiers.
This leaves access classification, site interpretation and skip counts unchanged. Restricted
parking notices still use 0015's `access_area` evidence and coverage rules.

Only the full file load seals the row count in `public.parking_publication`
in the same transaction. Changing the outlines invalidates the seal.
`accessstore.Store.ParkingFootprints` requires the current load ID and
digest, RD-088 classification, site evidence and matching seal. Reject stale,
missing or invalid evidence. An empty sealed set is distinct from a missing
publication.

For a stop strictly inside several nested or overlapping features, return
each typed OSM identity independently. A boundary point gives no evidence
for that feature. Without spans the query returns just the containing
features. With spans, resolve each source segment in the same load's sealed
`area_run_part` by way, ordinal and ordered node IDs. Never snap to a
nearby line. Clip to the supplied `From` and `To` and intersect separately
with each containing feature. Keep positive-length interior intervals
separate across holes and gaps. Reject ambiguous travel along a boundary.
Tangencies and isolated contacts contribute no length.

Results are ordered by OSM type and ID. Each `ParkingPart.Span` indexes
the input spans from zero. Parts follow span then traversal order, retaining
full source-segment fractions (decreasing on reverse travel). Only database
integration tests call this method pending verified legal reachability.
Containment establishes no parking eligibility, legal turn or route
permission. The client API and existing proof checks are unchanged.

**Proposed routing through parking areas.** With explicit graph evidence,
`warnedParkingGraph.provesBound` checks the combined FR-129 bound.
It applies `allowed` separately to each drive
using only its incident stops, then `withinWarnedBound` compares the
remaining directed intervals and all gate passages across the drives.
The tests supply the evidence. Neither the route shape nor the displayed
warning stretches establish source segments, legal transitions or parking
containment. The design below describes how to obtain that evidence and
apply the check. It grants no new offer, placement, discovery or routing
permission.

**One decision per pair (RD-079, RD-080).** Give the planner an internal
operation taking two consecutive user-entered occurrences, the checked
no-stop leg between them and an ordered list of proposed visits. Retain
these inputs in planner-owned state. Compute the comparison leg by the
ordinary #271 search with the two locations alone, before considering zones.
Keep its actual choice even when two gates tie. A promoted alternative,
a client shape or a previous insertion cannot replace it. Without a proved
warning there is no exception. Ordinary clean routing still applies.

Carry who chose each occurrence from request through review and replanning
(#256, #275). Resolve an accepted offer back to its original system choice,
zone, establishing feature, driving position and road occurrence. Keep
distinct offers at identical coordinates distinct. A coordinate match or
acceptance cannot create a user endpoint, even at an intermediate destination.
The coordinate fields in `httpapi/journeys.go` alone cannot establish that
history. Withhold an unbound insertion. Keep explicit placement separate.

**Evidence from one publication.** Bind the comparison, candidate routes,
car profile, tiles, access load and the following proposed indexes to the
same build. Reject mixed or changed evidence. Retain ordered OSM node
references for drivable ways, including unmarked ones, and legal directed
car transitions with turn restriction history. Link routed edges to source
way, consecutive node occurrence and offsets along that occurrence, retaining
direction. Repeated nodes and parallel roads make proximity insufficient.
Keep step 3's barrier check even for nodes absent from tile edge endpoints.

Overlay the comparison and all proposed drives on one partition. Cut at
junctions, barriers, changes of marking, parking outline crossings and every
traversal endpoint, including stops and partial edge snaps. A cut inside an
edge permits continuation, never a new turn. Use a common source offset for
each cut on both orientations. Reject ambiguous matching or gaps that could
hide travel. A gate and a destination halfway along one unsplit way now leave
a distinct part beyond the destination with zero comparison uses (AC10).

**Which parts lie behind a marking?** On the directed car graph search from
verified public approaches twice, once normally and once removing marked
parts and transitions passing marked barriers. Carry turn state through
both searches. An unmarked part with a legal clear approach has a witness
against “only across”. To establish “only across”, show reachability in the
first search and exhaust the second from all relevant approaches, considering
both legal directions of entry. A failed route request is insufficient.
An unmarked road beyond a gate, either trip endpoint and the extract edge
are not by themselves public approaches.

The [Owner decision](https://github.com/Caisesiume/TurfGPS/issues/300#issuecomment-8260098435)
requires an independent reviewed inventory of public entrances. Match the
search origins exactly against every reviewed inbound directed part and
initial turn history, including reverse approaches. Reject duplicates,
omissions and substitutions even on a claimed complete graph. Require
the same access load ID, extract digest, car profile and tile version for
the graph, review and independent inventory of legal transitions. Compare
all legal turns, including unreachable histories, before searching.

For any parking deduction, even from a directly marked comparison part,
prove every stop's actual arrival state reachable from a reviewed entry.
Prove its actual departure can reach a reviewed public exit by following
predecessors from those exits in the published legal transition graph.
Never infer an exit by reversing an entry. Preserve the legal transition
across the stop and match exempt traversals by direction and turn history.
These searches supply evidence only. Charge every gate on the actual
drives and retain the combined bound. Charging the entire drive without
deductions still needs no public inventory.

**Importing parking evidence.** The offline planner check
`warnedParkingGraph.provesPublishedBound` takes two independent streams
and a trusted publication record. The record pins both files by SHA-256
over their original bytes and names the exact partition. The graph builder
must identify that partition independently, including cut positions and
turn history assignments. Equal cut counts do not identify a partition.
Obtain the record separately from the input files. Its hashes check the
bytes and cannot establish that an entrance is public or a turn is legal.

Both files use tab-separated fields. The first line holds the format
(`review-v1` or `turns-v1`), access load ID, lowercase extract SHA-256,
car profile, routing tile version, partition ID and number of following
rows. Integers use unsigned decimal notation with no leading zeroes.
Each state is seven fields in order — way ID, zero-based source segment,
directed start and end node IDs, consecutive lower and upper cut ranks
in travel order, then positive turn history ID. Each review row gives
`entry` or `exit` and one state. Each turn row gives the incoming state
followed by its legal successor. Include histories outside the paths
chosen for this journey. Reject either file on a failed read, missing
or extra rows, ambiguity or disagreement with the checked graph.

**Preparing the offline engine inventory (#300).** From `service/`, use
the exact build identity and an independently obtained SHA-256 pin for
the engine expansions (64 lowercase hex digits).

```sh
go run ./cmd/turfgps parking-export inventory -load "$LOAD_ID" -extract "$EXTRACT_SHA256" \
  -profile "$PROFILE" -tiles "$TILE_VERSION" -partition "$PARTITION" \
  -expansions expansions.tsv -expansions-sha256 "$EXPANSIONS_PIN" -out engine.tsv
```

Use the TSV header above with `expansions-v1`, the five build fields and
the row count. Each row gives the consecutive ID starting at 1, the seven
state fields, allowed successor IDs, denied successor IDs and a dead-end
flag. Write each list in strictly increasing order, comma-separated, or
`-` if empty. Set the flag to `1` exactly when no successor is allowed,
otherwise `0`.

The offline command accepts at most 64 MiB of expansions input in total.
Each line, including its line ending, must fit in the scanner's 64 KiB
buffer. Do not assume these limits support country-scale builds. Stop if
either limit is exceeded. Never truncate the input to fit.

The command creates a new private `engine-v1` file and refuses existing
paths. It cannot detect states omitted by the engine or false denials.
Never infer access from missing evidence. Obtain an independent pin for
`engine.tsv` before using it below.

**Preparing a private direction worksheet (#300 AC18 D3).** From
`service/`, supply the exact load, extract, car profile, tile version and
partition from the build record. Obtain the engine SHA-256 separately
(64 lowercase hex digits). Stop if the inventory, identity or independent
pin is unavailable.

```sh
go run ./cmd/turfgps parking-export worksheet -load "$LOAD_ID" -extract "$EXTRACT_SHA256" \
  -profile "$PROFILE" -tiles "$TILE_VERSION" -partition "$PARTITION" \
  -engine engine.tsv -engine-sha256 "$ENGINE_PIN" -out worksheet.tsv
```

The command creates one new private TSV file and refuses existing paths.
The `review-worksheet-v1` header gives the same five identity fields,
state count and engine SHA-256. A column heading follows, then one row
per engine ID in ascending order, including dead ends. Keep all columns
as text to preserve IDs and trailing empty fields. The last four fields
(`public_entry`, `public_exit`, `reviewer`, `source`) start empty.
The worksheet cannot establish inventory completeness or public access.

An independent human reviewer checks each role separately against sources
for that map. Before transfer, compare the identity, pin and state columns
with a fresh worksheet from the same pinned build. In a separate private
`decisions.tsv`, use `review-input-v1`, the same five identity fields and
the number of approved roles. For each explicitly approved role write
`entry` or `exit`, copy columns 2–8 unchanged, then append the actual
reviewer and source for that role. Use tabs. Omit unknown and refused
roles. Never propagate approval across directions, cuts or histories.
If either role lacks an approval, stop. Obtain an independent pin for
the completed decisions before compiling. The worksheet itself cannot
be consumed as review evidence or authorize any stop.

**Compiling parking evidence.** From `service/`, run the offline compiler
only with inputs and SHA-256 pins obtained through separate channels.

```sh
go run ./cmd/turfgps parking-export -load "$LOAD_ID" -extract "$EXTRACT_SHA256" \
  -profile "$PROFILE" -tiles "$TILE_VERSION" -partition "$PARTITION" \
  -engine engine.tsv -engine-sha256 "$ENGINE_PIN" \
  -review decisions.tsv -review-sha256 "$DECISIONS_PIN" -out "$NEW_DIRECTORY"
```

Both inputs use the header above with their own format and row count.
In `engine-v1`, give every directed state a unique integer ID from 1 to
the number of states. Each row gives the ID, seven state fields and a
comma-separated list of **all** legal successor IDs, or `-` for a verified
dead end. Preserve each history across every interior cut. Obtain these
decisions from the routing engine for that build. Sample routes and the
planner's candidate graph cannot establish completeness. In
`review-input-v1`, append a reviewer and source reference to each
`review-v1` row. Record each reviewed public direction independently.
Keep this input private.

The compiler stages `turns.tsv`, `review.tsv` and `publication.json`
together. The JSON contains the build identity and input and output hashes.
Convey the approved input and output pins and the partition independently
to the consumer. In particular, changing the private reviewer or source
can leave both public TSVs unchanged. The offline planner reconstructs the
canonical manifest from the graph version and the four trusted pins and
requires an exact byte match, including the final LF. It then verifies
both TSVs and the graph as before. A matching manifest cannot authenticate
the publisher, certify the review or detect a source engine omitting an
entire legal branch.

**Checking the via-way fixture.** The Valhalla job checks a closed
component of seven synthetic one-way roads in the actual build extract.
It binds each continuous car route to directed source segments, including
the bend on way 13. The offline check reads the decoded restriction
from the pinned extract and matches complete ways in sequence. It carries
the history from 11 across both segments of 13, rejects a restart at the
bend or a restricted exit to 14, and keeps the approach from 12 distinct.
The engine must demonstrate all eleven
allowed transitions, including the straight route from 12. A missing
witness fails the check. The test compares the access load, engine stamp,
extract and routing tile contents before and after the routes. The planner
test independently consumes the same fixture rows through the compiler.

Only fixtures supply these inputs today. Production still withholds
parking detours pending reviewed public entrances, exhaustive routing
engine data and a matching cut graph for the exact build.

**Parking sets (RD-081, RD-082, RD-083).** Use the independent outlines
above. Membership flags, parking nodes and access polygons alone cannot
establish containment. Require whole-part containment after cutting and actual car
connections at the correct level. A geometric intersection gives no turn.
Unresolved containment supplies no exception.

1. For each stop take every parking area establishing it, including nested
   and overlapping areas. Work independently in each. Seed only unmarked
   parts inside it onto which a car can turn directly, past no marked barrier,
   from a comparison part actually driven and marked or proved behind a
   marking. A public approach before the gate, an intervening outside
   connector or a marked entrance cannot seed the set.
2. Follow legal car transitions from those seeds through unmarked parts
   within that same outline, crossing no marked barrier. Track visited
   transition states. A gate inside the outline stops that path. Never
   continue the search through a neighbouring lot and back. One enclosing
   mapped area still gets its own search (RD-083, N25).
3. Exempt a traversal only on a leg incident to that stop and only for a
   part reached in one of its own searches. On a stop-to-stop leg test
   each endpoint's sets independently. Never pool outlines before searching
   or carry an exemption to another leg. No barrier or marked part is exempt.

**Compare before returning any leg.** Build tentative drives with the usual
route, run, gap, entrance and stop checks. Keep refusals other than the
crossings under consideration, including the area limits in step 6. Check
the actual joined drive at each stop against its resolved arrival and
departure. Count each marked barrier passage by node identity and each
non-exempt traversal subject to the bound by directed source interval.
As a conservative proof, compare each orientation separately. A reverse
traversal cannot spend a forward count. Sweep ordered cuts per directed
node pair and way occurrence, adding comparison starts and subtracting
candidate starts, with opposite changes at ends. Combine all changes at
each cut before testing the balance over the next interval. A negative
balance fails. Coalesce duplicate reports of one gate passage
at a shared edge or leg boundary, never separate visits to the same node.
If continuity or passage count cannot be proved, withhold the candidate.

Sum across **all** legs, including those with no warning. For each key the
sum must be at most the no-stop count, absent keys counting as zero.
Thus outside–inside–outside–inside fails against one gate passage even
when each leg alone passes. Try the outside stop first or omit an unproved
stop. Recheck the whole pair after any insertion, removal, reorder or reroute.
Return only a complete checked sequence. Identify each leg crossing a marked
way or barrier as warned with its own FR-131 stretches. Preserve FR-130,
confirmation, the independent #293, #275 and #276 checks and the ceiling
using the accepted drives' own figures.

**Verification owed.** In #300's Valhalla fixtures establish each premise
from the same extract before testing AC8–AC12 (both allowed stops, extra
gate, unsplit way, repeated passage and tied routes) and AC13–AC17 (linked
lots, unrelated shortcut, false entrances, overlapping outlines and interior
gate). Include repeated partial intervals, a gate at a leg join, stale
publication and same-coordinate offers with different provenance.

### Avoiding, not only refusing

A refused leg is asked for again with the markings it crossed excluded, and the new answer is checked from step 2. An avoided leg may be slower than the one it replaces, so **the ceiling is checked again** on the journey carrying the avoided leg's own figures, and a journey that then exceeds it is treated as `CalculationSpecification.md § The absolute additional-time ceiling` treats any journey over it. The route API at 3.9.1 offers two exclusions (`docs/docs/api/route/api-reference.md`, lines 366–367): `exclude_locations`, "mapped to the closest road or roads", and `exclude_polygons`, which avoids "roads intersecting these rings". The run's own ways at a location the user entered are never excluded. Where the exclusions run out — the engine's limits or the planner's attempt bound — the leg is not produced, even if a connection avoiding the marking exists: a lost leg, never an unsafe one (ADR-0008, § Consequences).

**Where avoidance ends in no route between two locations the user entered, the leg is warned instead** (#271, step 6). The Valhalla adapter reads one answer, and no other, as `planner.ErrNoRoute`: error 442 to the route request, "No path could be found for input" (`docs/docs/api/route/api-reference.md` at 3.9.1, line 733, answered with HTTP 400). Every other ending — the attempt bound spent, too many places to avoid (157), a location with no road near it (171), a timeout, an error to the trace request, an answer crossing again what it was told to keep off — says nothing of the roads and leaves the leg refused. The planner then searches for less: from the engine's quickest refused answer whose run was admitted, it asks, marking by marking, for a connection keeping off that marking and crossing nothing the candidate does not, and takes any it finds, until every marking left is one the engine answers 442 for. A search that ends with none left produces a leg not warned; a search that proves nothing leaves the leg refused. `service/internal/planner/warned.go` holds the reading.

**The 442 is believed only where the engine says it kept off the marking alone** (S1 of PR #297's safety verdict). `exclude_locations` maps a place to "the closest road or roads", and at 3.9.1 a place within the node snap tolerance of a graph node — 5 m by default (`docs/docs/api/route/api-reference.md`, line 45) — is mapped to the node, and every road entering and leaving it is excluded (`src/loki/search.cc`, lines 914–930; `src/loki/worker.cc`, lines 180–195): the point on a marked way's short first edge, or a gate a few metres from a junction, keeps a route off the public road through that junction too, and the engine's 442 then says nothing of the marking. So before any 442 is read as "nothing avoids" — the one that ends avoidance and each that ends the search for less alike — the planner asks the engine which ways it keeps a route off at every place sent, through the `Exclusions` port it declares beside `RoutingProvider`, which the Valhalla adapter implements with `/locate` (the same search, `src/loki/locate_action.cc`, lines 12–16 and 43). It believes the 442 only where every way named is one the place was found on: the edge's way for a point on a marked way, and for a barrier the way of an edge the check found passing it, each one of the barrier's `access_barrier_way` ways. Anything else — a way beyond those, a place mapped to no road, an engine that cannot say — leaves the leg refused: a lost leg, never a warned one a connection avoids. Two things stay open. Where the guard holds, the warned leg rests on the engine's graph, which the planner does not hold. And a leg the guard refuses is lost although a connection avoiding the marking may exist, which `FR-129`'s fourth criterion asks to be produced, until a place can be sent to the engine without its snap reaching a junction; `node_snap_tolerance` 0 on an excluded location narrows that and does not close it (*§ What is not decided*).

The engine's limits are its configuration, `service_limits` in the tile set's `valhalla.json`; the defaults `valhalla_build_config` writes at 3.9.1 are 50 locations (`max_exclude_locations`, line 412), and a total perimeter of 10,000 m and 100 vertices across all polygons (`max_exclude_polygons_length` and `max_exclude_polygons_vertices`, lines 418–419). The adapter's tests today assert that a request carries neither (`service/internal/valhalla/valhalla_test.go`, beside `costing_options` and `linear_cost_factors`); the story that adds avoidance admits the two exclusions and nothing else.

### The access-marking indexes

```sql
access_way_pkey               btree (way_id)              -- step 3's join from the trace's way ids
access_barrier_way_pkey       btree (way_id, node_id)     -- the barriers on a traversed way
access_barrier_pkey           btree (node_id)
access_way_exit_pkey          btree (way_id, node_id)     -- the run's ends
access_site_member_pkey       btree (site_id, osm_type, osm_id)
access_area_pkey              btree (osm_type, osm_id)
CREATE INDEX IF NOT EXISTS access_area_geom_gist ON access_area USING gist (geom);   -- step 3's intersection
CREATE INDEX IF NOT EXISTS access_way_nodes_gin  ON access_way  USING gin (nodes);   -- ways sharing a node, for the run
CREATE INDEX IF NOT EXISTS access_way_geom_gist  ON access_way  USING gist (geom);   -- the marked way nearest a stopping position (FR-125's second criterion)
```

`CONCURRENTLY` is not needed: the tables are filled by the loader's swap, not written under readers. As in *§ The indexes*, none of this is proved until `EXPLAIN (ANALYZE, BUFFERS)` on step 3's statement and the run's query shows each used; the migration's acceptance includes it.

### The evidence CI owes

- **`migrations`** applies the migration and its verify file to a throwaway PostGIS: the coordinate guard on `access_way.geom` and `access_area.geom`; `access_marked` against every case `FR-125`'s criteria and #248's AC2 and AC14–AC17 name, each value exactly as the criterion spells it; a case for each of the Owner's three tag decisions (*§ What the tables hold*) — a node tagged `access=private` with no `barrier` key is a marked `access_barrier`, a way tagged only `motor_vehicle:backward=no` is a marked `access_way`, and a way tagged `access=private` and `motor_vehicle:conditional=yes @ (Mo-Fr 08:00-18:00)` is marked while one tagged only `motor_vehicle:conditional=no @ (Mo-Fr 08:00-18:00)` is not stored; a case for the Owner's ruling on #259 (`RD-066`, #255's AC9), that a directional permission lifts no plain marking: ways tagged `motor_vehicle=no` with `motor_vehicle:forward=yes` and `motor_vehicle:backward=yes`, `motorcar=no` with `motorcar:forward=yes` and `motorcar:backward=yes`, and `motor_vehicle=no` with `motorcar:forward=yes` and `motorcar:backward=yes` are each marked; and the `EXPLAIN` evidence above.
- **`valhalla`** builds tiles from the committed extract (`service/internal/valhalla/testdata/`), loads the same file into a PostGIS beside it with the service's own loader, asserts the two record one SHA-256, reads the file a second, independent way (`osmium cat` to OPL), and runs #255's, #248's, #253's and #271's criteria against both, #271's warned leg in `service/internal/accessstore/warned_integration_test.go`. Beside every way tagged `highway` and every `type=restriction` relation, the extract holds the box's area features carrying an access key, with the member ways and nodes they reference, and the synthetic cases (its README, § Content). A story whose case it holds no instance of extends it, and the README records the regeneration.

### What is not decided

- **The barrier tolerance's value.** The barrier tolerance of steps 3 and 5 is how near a barrier must lie to a stretch of shape to count as passed. **It is an enforcement constant (`CalculationSpecification.md § Conventions`), and its strict direction is upward**: a larger tolerance counts more barriers as passed and refuses more legs, and a smaller one misses barriers: set to zero, it misses every barrier the shape does not pass exactly through. It is taken from configuration with its origin, and **while it is unset the service serves no car leg**. A value below the floor the engine's coordinate precision sets is refused, as a malformed one is; the floor is derived at its definition site, `BarrierToleranceFloorMetres` in `service/internal/config` (#265), and is not restated here. Its value may be measured when the check is built: the largest distance between a barrier on a traversed way and the shape the engine returns there, against the extract.
- **The skip margin's value.** The skip margin of *§ Loading from the extract the tiles are built from* is how many more features, areas, ways and additional site members together, a load of the access markings may skip than its predecessor did and still go current (ADR-0009, D10; `FR-145`). **It is an enforcement constant, a number of features and not a ratio, and its strict direction is downward**: a larger margin lets a load that lost more marked features go current, and zero lets none go current that skipped more than its predecessor. It is taken from configuration with its origin, `TURFGPS_ACCESS_SKIP_MARGIN` and `TURFGPS_ACCESS_SKIP_MARGIN_ORIGIN` (`DEPLOYMENT.md § The tile build`), has no default, and **while it is unset no load goes current once any load has been made current** (`DECISIONS.md § RD-097`). No document gives its value (`DECISIONS.md § RD-096`).
- **The end tolerance's value.** The end tolerance of steps 1 and 5 is how far from a location a leg's shape may end, or start, and still meet it; `FR-127` records that no document gives its value, and `CalculationSpecification.md § Enforcement constants that do not yet exist` defines it without one. **It is an enforcement constant, and its strict direction is downward**: a smaller tolerance refuses more legs, and a larger one lets a gap go unchecked and serves legs whose ends lie farther from the locations they were asked between. It is taken from configuration with its origin and set at deployment (`DEPLOYMENT.md`), by the Owner's ruling on #250, and **while it is unset no leg is served, so nothing is planned**. Its value may be measured there: each refusal names the end, its distance from its location and the tolerance.
- **Long legs.** `trace_attributes` is limited at 3.9.1 to an input shape of 200,000 m and 16,000 points by default (`service_limits.trace`, `scripts/valhalla_build_config` lines 392–396); a leg of *§ D5*'s scale exceeds them. Whether a long leg is traced in pieces, or the limits raised, and to what, is the story's.
- **The exclusion limits and the attempt bound.** Which `service_limits` values the deployment sets, and how many re-requests the planner makes, are not chosen. Whether `exclude_locations`' snapping to "the closest road or roads" excludes an unmarked neighbour, and so loses legs, is unmeasured across the extract; between two locations the user entered the engine is asked what it excluded, request by request, and a 442 to an exclusion reaching a neighbour warns no leg (*§ Avoiding, not only refusing*). How often a leg is lost so, and how a place can be sent so that the engine's snap never reaches a junction, are not chosen.
- **How the optimizer proposes legs from matrix figures**, which carry no path to check and so enter no cost, ranking, stated time or ceiling check (*§ The route check*; ADR-0008, § Consequences).
- **The drivable-connection check of a gap** (step 5). Until it is built, a leg short of a stop at either end serves no stop.
- **openrouteservice.** Whether it can return way ids for a leg is not established; until it can, it serves no car leg.
- **How the service reads the tile set's SHA-256** left this list with #249: `DEPLOYMENT.md § The tile build` fixes it, and `internal/valhalla`'s `TileIdentity` reads it. Where the identity is unknown, the service still plans nothing.
- **Direction and conditions.** The check cannot yet tell which direction a leg runs a way in, so a feature marked in either direction is marked in both; and the access keys' `:conditional` forms are ignored until conditions can be evaluated (*§ What the tables hold*). Reading either more finely is a change to a safety rule, and the Owner's.
- **Volume.** Nothing has measured how many features of *§ D5*'s extract carry any of the twelve access keys, nor the tables' size.

---

## Still owed by this document

Sections this document owes independently of the content moved into it: **failure handling**, **observability**, and **security architecture**.

The **deployment model** left this list on 14 August 2026, having been handed to `DEPLOYMENT.md` as this section always said it would be. That document now exists and carries it: the runtime target, where the deployment configuration lives, and how it accounts for the statefulness *§ Runtime topology* above requires it account for. What it still owes — host sizing and the pipeline among it — is listed in *DEPLOYMENT.md § Still owed by this document* and is owed there rather than here.

The **schema** left this list on 6 August 2026, and only for the two tables *§ The schema* proposes — the synced zone table and the plan store behind `PlanStore`. The **OSM-derived feature tables** of *§ D4* are still owed and sit deliberately outside that section: they carry the enforceable exclusions in access classification, which makes them a safety surface owed its own design and its own review rather than an appendix to this one. What else that section leaves open is listed in *§ What this section does not cover*.

The **access markings** were designed in *§ The access-marking tables* on ADR-0008 (#248). Road class and speed evidence are covered under *Stopping ways* (#399). Barriers as obstacles to access, `layer`/`bridge`/`tunnel` relationships and parking discovery beyond shared nodes still need their own design and review. *§ Proving stops along a warned leg (#300)* describes the outline evidence needed for routing only.

---

## Open questions owned by this document

* **Self-hosting versus metered APIs at global scope.** The largest cost risk in the project, stated under *The cost consequence*. D5 defers it; the adapter pattern makes it replaceable. It is not answered.
* **Elevation coverage and capacity** — evaluate the D6 adapter on the intended footprint under realistic load before deployment.
* **Concrete per-journey call and latency figures**, per *The call budget*.
* **Cross-device transfer** — anonymous server-side storage keyed by a short code, per *Persistence and cross-device transfer*. Proposed, and open to revision.
