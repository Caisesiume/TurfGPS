# Offline terrain clearance

`elevation.OpenClearance(path, digest, load, grades)` reads one local file and passes the checked records to `NewTerrain`. The [live recommendation service](../DEPLOYMENT.md) opens this file when configured and binds it to the current map publication.

An operator must review the underlying independent observations for the full traversal in each direction, including intervening terrain, surrounding crossings, gates and restricted areas. Route success, vertex density, raster pixels and way tags alone cannot establish clearance.

Pin the lowercase SHA-256 of **all reviewed bytes** separately from the file. The pin establishes byte identity. The operator remains responsible for source authenticity, freshness and the meaning of material labels. Recheck the evidence when the map changes. Supply the precise map publication and an independently opened survey for that publication. Use nil grades only when no survey is configured. Abort on any configured input error.

## Version 1

Use ASCII fields separated by one tab, LF between rows and an optional final LF. No quoting, padding, blank rows or comments. The file limit is 4 MiB, each row at most 1,024 bytes excluding LF. Write one header followed by 1–1,024 records. This fictional example uses literal tabs.

```text
terrain-clearance-v1	8	aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
site	3	57.001	11	25	57	11	parking	n	91	none	yes
out	field-A	yes	yes	clear	clear	1
42	57	11	57.001	11	stone
back	field-B	yes	unknown	unknown	blocked	1
42	57.001	11	57	11	unknown
```

The header holds the version marker, map load ID and lowercase 64-digit extract SHA-256. Both identifiers must match the supplied load.

For a shared parking node, match the [stop review](stops.md) on the same
publication, zone, target, driving way and exact car coordinates. Use
`parking`, `n` and the review's tenth field as the feature identity.
The driving way stays in field 5 of the `site` row. Keep the clearance
format at version 1. Neither `none` nor a clear traversal establishes
absence of marked site membership. The planner checks that separately.

Each record has the following rows in order.

1. `site`, zone ID, target latitude, target longitude, driving way ID, car latitude, car longitude, feature kind, OSM type, OSM ID, restriction, drivable.
2. `out`, source, connected, areas clear, structures, barriers, step count. Follow with exactly that many step rows in travel order from car to target.
3. `back` with the same fields and its own step rows in travel order from target to car. When both traversals exist, reverse the order and endpoints exactly, retaining way IDs.

Each step holds way ID, start latitude, start longitude, end latitude, end longitude and surface. Stretches must be continuous and physically nonempty. To omit one unobserved traversal, write only its direction label and `unknown` separated by a tab, without steps. At least one traversal is required.

## Field values

- IDs and counts are positive decimal integers without signs or leading zeros. Zone IDs fit signed 32 bits and other IDs fit signed 64 bits. Each observed direction has 1–4,096 steps.
- Use latitude in [−90, 90] and longitude in [−180, 180]. Use the shortest round-trip decimal spelling for binary64 in fixed notation (Go `strconv.FormatFloat(v, 'f', -1, 64)`). Write zero as `0`.
- Feature kind is `parking`, `lay-by`, `rest-area`, `service-road` or `permission`. Type is `n`, `w` or `r`. A service road must identify the driving way itself. Restriction is `unknown`, `none` (checked, none recorded) or `recorded`.
- Drivable, connected and areas clear accept `yes` or `unknown`. Structures accept `unknown`, `clear` or `separated`. Barriers accept `unknown`, `clear` or `blocked`.
- Source identifies the direction's review record and matches `[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}` excluding `unknown`.
- Use `unknown` for unverified or mixed material. Verified uniform material labels match `[a-z][a-z0-9_-]{0,63}` excluding `unknown` and `mixed`.

Duplicate site/path records, inconsistent targets for a zone, inconsistent restrictions for a feature of the same kind and conflicting known materials on the same physical way stretch invalidate the whole file. Physical aliases at poles and the antimeridian count for material conflicts only when comparing route identities. Lookup retains the original coordinates.

Missing observations stay unknown. A confirmed separation or barrier in either direction survives missing grades, an unknown surface or an absent opposite traversal. The example retains a barrier and cannot establish a complete profile.
