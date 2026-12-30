# Reviewing service-road and parking stops

A synthetic walking example with literal tabs follows. Replace both publication identifiers and every example observation before use.

```tsv
stops-v1	8	aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
3	57.001	11	42	57	11	service-walk	roadside	field-27
```

The header pins the map load ID and lowercase map SHA-256. Each service row gives the zone ID, target latitude and longitude, service way ID, stop latitude and longitude, decision, manoeuvre and review reference. The service way identifies both the driving way and the mapped service-road feature (OSM way, no restriction recorded). The planner checks the feature before car correlation and checks the resolved way again afterward.

## Adding parking reviews

A `stops-v2` file accepts the same nine-field service rows as `stops-v1`.
For parking, keep the driving way ID in field 4 and append the parking
node ID as field 10. Use `parking-walk`, `parking-direct` or `exclude`.
This synthetic example uses literal tabs.

```tsv
stops-v2	8	aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
3	57.001	11	42	57	11	parking-walk	parking-or-rest	field-27	9007199254740993
```

Copy the positive signed 64-bit node ID as decimal digits without passing
it through floating point. Verify that the driving way references this
`amenity=parking` node and that its exact coordinates match the checked
route vertex and resolved car stop. Nearby points and polygons do not
qualify. A marked site's membership vetoes the suggestion even with
`access=yes`. Never substitute a service review at a rejected parking point.

For either feature, record a refusal with `exclude` and manoeuvre `-`.
Keep field 10 for parking refusals. Use a walk decision only after checking
hard exclusions. It supplies no direct evidence and cannot force a walk
within direct range. Outside direct range walking validation still applies.

## Direct evidence

Append the following block to a header for a separate synthetic example. Each direct row requires its own ground record, complete way and ordered node rows. Repeat the closing node exactly. For a parking example under `stops-v2`, change `service-direct` to `parking-direct` and append the parking node ID to the review row. Keep the entire ground block.

```tsv
3	57.00001	11	42	57	11	service-direct	roadside	field-27
ground	clear	clear	conflicts-clear	known-surface	complete-compatible	profile-2
way	73	area:highway=service	surface=asphalt
1	56.999	10.999
2	57.001	10.999
3	57.001	11.001
4	56.999	11.001
1	56.999	10.999
```

1. Check the [stopping and access rules](../SPECIFICATION.md) against the exact published extract and independent site records. Each positive decision attests a drivable stop with no independent exclusion or recorded restriction. Record the observed manoeuvre as `roadside`, `intersection` or `parking-or-rest`. This affects timing only. Keep “We’re unsure whether you can stop here.”
2. For `service-direct` and `parking-direct`, check the entire link to the zone. In order, the two `clear` fields attest clear structures and levels including surrounding crossings, then clear barriers. Check conflicting features separately (`conflicts-clear`) and establish the surface throughout (`known-surface`). Require an independent complete, compatible ground profile (`complete-compatible`) with a distinct source reference. Endpoint proximity, a single shared raster cell, routing success and surface tags alone cannot establish these findings. Retain the source records for audit. The loader checks identifiers and geometry but cannot authenticate field observations or verify that the operator copied every map fact.
3. Copy the closed OSM way ID and **all** tags as individual tab-separated `key=value` fields, then each node ID, latitude and longitude in reference order. Both versions accept only a single mapped `area:highway=service` way supported by `planner.GroundWay`. The whole link must be strictly inside it. Supply no simplified outlines, omitted tags, multipolygons or parking perimeters. Withhold direct evidence if the review is incomplete or this format cannot represent it. See [RD-101 and RD-102](../Requirements/DECISIONS.md#rd-101--can-direct-access-be-established-without-level-tags).
4. Keep live road, car correlation, ground geometry, tolerance, route, walking and [terrain checks](clearance.md) enabled. A review supplies no walk or permission to bypass them. Omit unreviewed sites. Missing positions and mismatches are excluded.

## Screening measured coordinate uncertainty

Opt in with `stops-v3`. It accepts v2 stop blocks unchanged. Only v3
accepts the following optional rows immediately after a positive stop
block (after the closing node for direct access). This synthetic example
uses literal tabs. Its numbers are examples only.

```tsv
stops-v3	8	aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
3	57.0001	11	42	57	11	service-walk	roadside	field-27
measured-m	2.5	survey-A
borderline	4	10	2.5	survey-A	visit-B
```

Record `measured-m` once per measured zone, before its first borderline
review. Give the independently measured positive radius in metres (shortest
round-trip fixed decimal) and its source reference. The preceding stop
supplies the exact zone ID and target. The measurement covers every allowed
stop for that pair, including earlier rows. Historical zone moves cannot
establish error. There is no default radius, automatic calibration or
user-supplied evidence. Without a measurement, classification is unchanged.

Add `borderline` only after a separate positive review confirms that
uncertainty can change classification at this exact visit. Record the
zero-based route vertex, direct limit in metres as configured, repeated
radius and measurement reference, then the review reference. The preceding
stop fixes the driving way, feature and position on the pinned map.
Duplicate or conflicting records invalidate the file.

The planner screens automatically. A borderline visit stays out of ranking.
Only a matching review permits reserve consideration after rejection, subject
to all other checks. The snapshot is the verified SHA-256 of the entire
review publication. It carries no Turf feed timestamp. Recheck all records
before repinning.

## Publishing

Use UTF-8 TSV with LF, an optional final LF and no blank lines or comments. The file limits are 4 MiB, 1,024 bytes per line, 1–1,024 reviews and at most 4,096 node rows per outline including closure. Use positive canonical decimal IDs (signed 32-bit zone, signed 64-bit others). Use WGS84 latitude then longitude in shortest round-trip fixed decimal form without negative zero. References match `[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}`. Use one target per zone and one review per zone and position. Shared positions require consistent timing. Repeated way and node data must agree.

Compute the lowercase SHA-256 of the final reviewed bytes locally, for example with `(Get-FileHash -Algorithm SHA256 -LiteralPath ./stops.tsv).Hash.ToLowerInvariant()`. Pin the digest separately. Call `elevation.OpenStops(path, digest, load)` with the active map publication. Abort on error. Use the same snapshot for `Excluded`, `Manoeuvre` and `WithRouteServiceStops(stops.CheckGround)`. Recheck and repin after any change, including republication with an identical extract and a new load ID.

## Exact obstacle layer

Every live recommendation requires a separate reviewed vector file, including
for direct stops. A ground review can say `clear` even when a canal separates
the car from the zone. A barrier on that link rules out direct access.
A walk must pass its own checks.

### Review the source

Use the same **unfiltered PBF** as the active map load. Independently check
the inventory against the source before claiming coverage. Trace relevant
nodes, ways and relation members, including streams, water areas and islands,
railways, walls, fences, crossings and levels. Preserve holes and exact
geometry. Check for clipping, missing members and map gaps. Record unresolved
features as `unknown` and leave areas without complete evidence outside
coverage. An empty map patch, a rendered tile or a successful route cannot
establish clearance. Never promote generated output without this review.
Retain the source references and completeness review for audit.

### Prepare an offline source inventory

Use a local, unchanged copy of the unfiltered extract and a fresh output
path. In `service/` (see Architecture.md § D8), set `PBF_SHA256` from the
active map publication's independently recorded digest of the complete PBF.
Supply it once as 64 lowercase hexadecimal digits.

```sh
GOPROXY=off go run ./cmd/turfgps obstacle-inventory -expected-sha256 "$PBF_SHA256" ./map.osm.pbf > candidates.jsonl
```

A mismatch fails without a digest trailer. Computing the expected value
from the local copy would miss truncation at a valid block boundary.
The original command still reports the local digest without verifying it.

```sh
GOPROXY=off go run ./cmd/turfgps obstacle-inventory ./map.osm.pbf > candidates.jsonl
```

Discard partial output on any error. Require a zero exit and compare the
last line's `pbf_sha256` with the active map digest. Record the load ID
separately. The command streams three passes over a seekable file, comparing
digests. It retains typed dependency IDs up to `-max-refs` (default 5000000),
plus reader blocks, individual output records and a sorted list of missing
IDs. Raising the limit before the filename increases possible memory use.

Read the JSON lines by `kind` and decimal string `id`. Inspect the tags,
node `lat_lon` pairs, ordered way `nodes` and relation `members` with roles.
Candidates include water, waterways, reservoirs, barriers, railways,
level tags, crossings and fords. Direct members and their way nodes can
appear without candidate tags. Join trailing `missing` (object kind) and
`id` pairs back to every referring object. Investigate `gap` and
`conflicting_tags` even if all IDs appear. Nested relations are unresolved
and their own dependencies are only traced if independently selected.

Tag selection can miss unusual tagging, water indicated only on members
of an otherwise untagged multipolygon, and crossings without explicit tags.
Check the original extract for these, clipping, ring closure, holes and
actual connectivity. The inventory never establishes coverage, clearance
or a crossing decision. Keep it separate from reviewed publication files.

#### Trace regional gaps

Add `-regional-gaps` to either inventory or linked audit commands. For example,
from `service/` run

```sh
GOPROXY=off go run ./cmd/turfgps obstacle-inventory -regional-gaps -expected-sha256 "$PBF_SHA256" ./map.osm.pbf > regional.jsonl
```

A fourth digest-checked pass emits one `regional_gap` per observed path
before the usual `missing` rows. Read `target_kind` and `target_id` with
the candidate `parent`, relation member `role` and optional `via_way`.
For example, a missing inner way points directly to its multipolygon.
A missing node on that way points to the same parent via the way ID.
Shared ways retain each parent. A present nested relation remains
`nested_relation_unresolved`, while an absent one is `missing`. Other
reasons include `too_few_nodes`, `no_members` and `conflicting_tags`.

The summary counts path occurrences in `regional_gaps`, including repeats.
`distinct_missing` counts absent typed IDs once, using `shared` for IDs
with parents in several classes. Sum these buckets to reconcile with
the usual missing rows. Parent classes describe tag evidence only.
Water-related candidates take precedence over other obstacle tags
(barriers, railways, cliffs and selected man-made features), then
`context` (level, crossing or ford). The first matching key alphabetically
within that class supplies the example. Conflicting relations use
`conflict` without choosing a tag. Inspect the value and relation type,
including negative tags and routes. A tag cannot prove a physical obstacle
or establish whether the gap affects a particular reviewed span.

The report retains one class per missing ID and independently limits
direct relation-to-way memberships, counting repeats, to `-max-refs`.
Clipping can explain missing references but cannot be inferred from them.
Check ring geometry, omitted features and nested dependencies separately.
Even zero gaps or matching links leave regional `coverage` at `unknown`.

### Write obstacles-v1

This synthetic TSV uses literal tabs. Way 73 crosses the stream on the
reviewed walking span. Replace all identifiers, geometry and observations.

```tsv
obstacles-v1	8	aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa	4
coverage	sheet-1	POLYGON ((10.99 56.99, 11.01 56.99, 11.01 57.01, 10.99 57.01, 10.99 56.99))
barrier	stream-2	LINESTRING (11 56.999, 11 57.001)
unknown	gate-3	POINT (11.005 57.005)
crossing	visit-4	stream-2	73	57	10.9999	57	11.0001
```

Use LF and one tab between fields. Limit the file to 4 MiB and 4,096
records including at least one coverage polygon. After `obstacles-v1` write the active load ID, lowercase PBF SHA-256
and exact record count excluding the header. Each source ID and crossing
review ID must be unique across the file and match
`[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}`.

- `coverage` takes a source ID and one WKT `POLYGON`. One polygon must
  strictly contain each individual span in full. Check the direct link,
  every outward and return walking span, walks between zones and even
  short gaps between mapped endpoints and actual positions. Endpoints
  inside are insufficient. Touching a boundary, passing through a hole or
  relying on partial coverage from adjacent polygons fails that span.
- `barrier` and `unknown` take a source ID and one WKT `POINT`,
  `LINESTRING` or `POLYGON`. An unknown intersection vetoes the span
  even with a crossing review. Use strictly two-dimensional WGS84 XY
  (longitude then latitude) for all WKT. Exclude poles and longitude wrap. Keep longitude strictly between
  -180° and 180° and each geometry narrower than 180° of longitude.
- `crossing` takes a review ID, the referenced barrier source ID, mapped
  way ID, then **latitude, longitude** for the first endpoint and again
  for the second. The span must intersect that barrier. Verify passage
  in both directions and record it once. The review applies
  only to that exact walking span in either order on that way and only
  to that barrier. It cannot authorize direct access or clear another
  obstacle. Independent [walk clearance](clearance.md) and all existing
  route, terrain and return checks still apply.

### Audit linked geometry offline

Optionally use `osm:node:5`, `osm:way:5` or `osm:relation:5` as a WKT
record's source ID. Use lowercase and canonical positive signed 64-bit
decimal IDs. These are three distinct objects. Audit mode reserves the
`osm:` prefix, rejects malformed links and requires at least one link.
Other IDs appear as `unlinked`. Keep crossing review IDs unlinked and
update any crossing references when renaming a barrier. The runtime
treats these IDs as ordinary tokens.

From `service/`, supply the independent publication pins and load ID.
The command validates the TSV with `OpenObstacles` and checks all three
PBF reads before reporting.

```sh
GOPROXY=off go run ./cmd/turfgps obstacle-inventory -expected-sha256 "$PBF_SHA256" -load-id "$LOAD_ID" -review ./obstacles.tsv -review-sha256 "$REVIEW_SHA256" ./map.osm.pbf > audit.jsonl
```

Links bypass candidate tag selection. Compare node points and way lines
or single-ring polygons in exact decoded XY order, including closure by
node ID for rings. For a multipolygon with one outer way, preserve its
start and direction. Each hole still requires one closed way in inner
member order, with its original start and direction.

Several open outer ways may form one simple ring. Match every consecutive
node pair to exactly one review edge and vice versa. Member order, ring
start and traversal direction may vary for this split outer only. Joins
require identical node IDs. Equal coordinates alone cannot join ways.
Reject forks, gaps, disconnected cycles, repeated vertices except closure,
and repeated edges. Never round or simplify. Nested relations, conflicting
relation tags, repeated members, missing dependencies and unsupported
roles cannot match. Duplicate linked objects or dependencies abort the audit.
In addition to the inventory dependency limit, the same
`-max-refs` value independently caps retained relation member and way node
references combined, counting repeated references.

Audit JSONL replaces candidate objects with `source`, `status` and `detail`
rows in TSV order. Inspect the first discrepancy per link. A `mismatch`
or `unresolved` link fails the command without a digest trailer. Use failed
output for diagnosis only. A successful run ends with `pbf_sha256`.
Inventory `missing` rows remain visible even for unrelated dependencies
and alone do not fail a linked comparison. Keep the separate full inventory
for gap and tag review. A `match` checks only linked geometry. It grants
no coverage, clearance or crossing permission and cannot detect omitted
features or verify the source's completeness.

### Validate before use

Check counts, IDs, references, geometry and both coordinate orders locally.
Compute `(Get-FileHash -Algorithm SHA256 -LiteralPath ./obstacles.tsv).Hash.ToLowerInvariant()`
over the final reviewed bytes and pin it separately from the map digest.
Validate with `elevation.OpenObstacles(path, digest, load)` against the
active publication. Abort on error. The digest verifies bytes alone.
Recheck and repin on every new load, even for identical PBF bytes.

Use the same snapshot to wrap the existing ground and mapped walk providers
with `CheckGround` and `CheckWalks`. Locally compare a covered clear link
with one across the example stream. The latter must never go direct, even
with the crossing row. Check that changing the way or shortening the span
loses the crossing and that an unknown or uncovered endpoint gap blocks
the walk. Missing or mismatched evidence must never yield a direct stop.
