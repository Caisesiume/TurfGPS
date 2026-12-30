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
