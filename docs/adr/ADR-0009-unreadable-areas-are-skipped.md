# ADR-0009 — An area or way the loader cannot read whole is skipped with a warning, and the load continues

**Status:** accepted — 2026-12-06, by the Owner on PR #306, in two decisions: the first for area relations ([#issuecomment-7458594087](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7458594087)), the second widening it to a closed way the loader cannot draw, a way whose geometry cannot be built and a marked site that cannot be read whole ([#issuecomment-7458913950](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7458913950)); each is the lead's record of the Owner's answer to its AskUserQuestion. In force from the merge of the PR that adds it, which the Owner merges.
**Source:** the lead's question, [#issuecomment-7457657217](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7457657217), and the six-country count it rests on, [#issuecomment-7457647168](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7457647168); for the second decision, the analyst's question in PR #308's description, recommended by the lead. The requirement records are `DECISIONS.md § RD-094` and `§ RD-095` and `FR-144`, filed on PR #308. Where this record and those comments or records differ, the comments are the Owner's, the records are the analyst's, and this record is the defect.
**Relation:** supersedes, for areas and ways, the rule of `Architecture.md § Loading from the extract the tiles are built from` that a feature lost on load fails the load, which #255 applied to ways, #253 (PR #296) to areas, and #301 extended to old-style area relations (`DECISIONS.md § RD-087`, `§ RD-093`). Leaves ADR-0008 standing: the markings are still read from PostGIS and every car leg is still checked against them. A feature taken whole whose row the writer then loses still fails the load.

## Context

`FR-128` (#253) refuses a driving leg through an area the map data marks private or access-restricted, and `FR-125` one along a marked way. The loader (`service/internal/accessload`) reads those features from the extract the tiles are built from. Until this record, any of them it could not read whole failed the whole load, so that a marked feature was never read as unmarked because the loader could not build it. There were four families of such features:

- **An area relation carrying an access key that cannot be drawn** (#253): it names a relation, names no way, names a way or a node the file does not hold, or names ways that do not close into rings, or a closed way has too few nodes to enclose anything.
- **An old-style area relation** (#301): a relation carrying no key that defines a feature, whose marking sits on a member way that is neither an area nor a road, or one that names a relation or a way the file does not hold, so that the marking cannot be checked.
- **An area read whole that PostGIS draws nothing from** (#253): linework that closes into rings enclosing no area, such as a ring out and back along one line.
- **A way carrying an access key whose geometry cannot be built** (#255): it names a node the file does not hold, or has fewer than two nodes.

The count on PR #306 read the Geofabrik extracts of 2026-12-05 for the six countries of `Architecture.md § D5` with the real reader and with a copy of its rules. **Five of the six fail to load:** Sweden, Norway, Finland, Germany and Great Britain. They fail on `main` too, through #253's rules alone. Only Denmark loads. Across the six files, 17 old-style relations name a relation, 73 name a way the file does not hold, and 2 carry the marking on a member that is no road. Among the relations carrying a key, 7 name a relation, 1 names no way and 6 name a missing way. Most of the missing ways are cut off by the extract's edge, and most relations naming a relation are wrapper relations with only a `name`. Failing the load therefore made the system unusable in most of the countries it is meant for. The Owner's goal is to be as compatible with all countries as possible.

The lead's recommendation for area relations was to **fail closed locally**: mark every member way of an unreadable relation and refuse legs crossing its extent, so the load continues and no marking is lost. The question set it against **skip them, log a warning**, described to the Owner as "Every country loads, but a private area we couldn't read becomes routable. Not recommended: unsafe." The first decision left the last two families, and a marked site the file cannot read whole (`DECISIONS.md § RD-089`'s (c)), failing the load, because the question named area relations alone; the second question asked whether the same rule reaches them, and the lead recommended that it should.

## Decision

The Owner chose, against the lead's recommendation, verbatim: **"Skip them, log a warning"**. Then, on the lead's recommendation, verbatim: **"Yes, same rule (Recommended)"**, whose description read: "Consistent with your goal that every country loads: skip, log and count them. Roads keep their own tags where they can be read. Folded into #306 before it merges."

What is now true:

- **D1 — An area the loader cannot read whole is skipped, and the load continues.** That covers each class above: an old-style relation with a marked member that is no road, one naming a relation, one naming a way the file does not hold, and a relation carrying a key that names a relation, names no way, names a way or node the file does not hold, has a member way of fewer than two nodes, or whose ways do not close into rings. It also covers a closed way of fewer than three distinct nodes, or naming a node the file does not hold. Its area is not stored in `access_area`.
- **D2 — An area read whole that PostGIS draws nothing from is skipped, and the load continues** (`not_drawn`). The writer finds it as the area table is written, and the load record counts the areas drawn.
- **D3 — A way whose geometry cannot be built is skipped, and the load continues.** A way carrying any of the twelve access keys that names a node the file does not hold (`missing_node`) or has fewer than two nodes (`too_few_nodes`) is not stored in `access_way`, whose `geom` the schema requires (`migrations/0003_access_markings.sql`).
- **D4 — Every way keeps its own marking wherever its line can be built.** A way carrying any of the twelve access keys is in `access_way` with its own values whether or not an area it belongs to is skipped, a closed way skipped as an area among them. Only the area's fill is lost.
- **D5 — A barrier is never skipped.** A barrier is a node the file holds, with its own coordinate, so the reader always reads it whole; there is no barrier class under this rule. A barrier on a skipped way keeps its row in `access_barrier` and its pair with the way in `access_barrier_way`, by their ids.
- **D6 — Each skipped feature is logged once for each table it is not stored in, as a warning.** The warning names the feature's OSM type and id, the reason and the member or node it concerns, and no coordinate. A feature with several reasons for one table is warned of once, by the first found. A closed way naming a node the file does not hold is warned of twice, as a way and as an area.
- **D7 — The skips are counted with the load, one per warning.** The loader's summary line, logged when the load is current, carries the count of skipped areas and of skipped ways in total and by reason (`areas_skipped`, `ways_skipped`). The counts the load record holds are of the features taken whole, so the writer's check that every feature taken is written still holds for them.
- **D8 — A marked site's member the file cannot read whole falls under the same rule** (`DECISIONS.md § RD-095`, second ladder edge): the member is skipped, warned and counted, and the rest of the site loads. Sites are not loaded yet; that is #303's to build, and nothing here builds it.

## What the route check sees of a skipped way

`Architecture.md § The route check` reads a way's marking in two ways: by the way ids of a leg's edges (step 3), and by position (step 4's run, step 5's gap, and #256's stopping-position check when it is built).

- **By way id it loses nothing.** The ids it reads are the ids of the edges the routing engine built from the same file. Valhalla 3.9.1 builds no edge from such a way: it drops a way of fewer than two nodes as it parses (`src/mjolnir/pbfgraphparser.cc`, lines 2361–2365), and builds no edge from a way any of whose nodes has no coordinate (`src/mjolnir/graphbuilder.cc`, lines 241–255). No leg therefore runs along a skipped way, and there is no id of it on a leg to fail closed on. Keeping its marking by id in `access_way` would need a schema change, since `geom` is required and `nodes` must hold two ids, and would protect no leg.
- **Its barriers are still found by id.** A barrier on it keeps its row and its pair with the way, and a barrier at a node it shares with a way that has edges is paired with that way too.
- **By position it is not seen.** A gap's segment passing it (step 5), and a stopping position near it (#256), are not refused by its marking.
- **The run's network does not hold it.** Where a skipped `highway` way meets a marked way, the junction reads it as a way not marked, so the marked way has an exit there. The least run from a location on the marked way can then end sooner, which is a smaller bound and refuses more legs, never fewer; and a location on the skipped way itself has no least run, which refuses the leg.

## Consequences

**Obliged:**

- `Architecture.md § Loading from the extract the tiles are built from` and `§ What the tables hold` state the skip, and the loader's code and tests follow it (PR #306).
- The requirement records, `DECISIONS.md § RD-094` and `§ RD-095` and `FR-144`, by the analyst on PR #308.
- The production extract is still cut so that multipolygons stay whole (#304), which keeps the number of skipped areas low. An operator reads the skip counts of each load.

**Given up, stated rather than implied:**

- **A marked area the loader could not read or draw is routable.** A leg through a private or access-restricted area whose relation names a relation, lost a way at the extract's edge, is drawn by the older tagging, or encloses nothing PostGIS can draw, is not refused by the area. It is refused only where it runs along a marked way or past a marked barrier. This is the outcome the question named unsafe, and the Owner accepted it so that every country loads. `Architecture.md § The route check` still refuses every leg crossing an area the table holds.
- **A skipped way's marking is lost to every check by position** (above).
- **The fail-closed guarantee of a feature lost on load holds only for features taken whole.** For a feature the file does not hold whole, a warning and a count replace it. Nothing stops planning on a load that skipped features.
- **The writer's area check no longer catches a defect that draws nothing.** Such a defect now shows as `not_drawn` warnings and count, not as a failed load. The integration test that compares `access_area` with an independent reading of the committed extract (`service/internal/accessstore/area_integration_test.go`) is what still catches it.
- **The old-style guard is a warning only.** It no longer protects a route from an old-style area. It tells the operator where the marking was read as a way's.

**What still fails the load:** a count of features taken whole that disagrees with the rows written, and a database error writing any row, among them a PostGIS error drawing an area rather than drawing nothing.

**Reversibility: high.** The change is in the loader alone, with no schema change. Returning to failing the load, or moving to the lead's fail-closed-locally option, is a change to the loader and a new decision.

## The six countries, reader and writer

`turfgps load-access-markings`, the reader and the writer, run on CI (`ubuntu-24.04`, PostGIS 17-3.6) over each Geofabrik country extract downloaded on 2026-12-06, one throwaway database each, on PR #306's code at `722ac93`. **All six load, and each load record is current.** Each country's counts of areas read and skipped are the same as the reader-only count on the 2026-12-05 files.

| | areas drawn | areas skipped, by reason | `not_drawn` | ways skipped | ways / barriers written | load time / peak memory |
|---|---|---|---|---|---|---|
| Denmark | 28,878 | 0 | 0 | 0 | 83,111 / 21,951 | 2 min 9 s / 0.3 GB |
| Finland | 58,030 | 7: `missing_way` 6, `relation_member` 1 | 0 | 0 | 172,699 / 38,412 | 7 min 38 s / 0.6 GB |
| Sweden | 50,043 | 17: `missing_way` 14, `relation_member` 3 | 0 | 0 | 111,892 / 48,900 | 4 min 14 s / 0.5 GB |
| Norway | 20,408 | 5: `missing_way` 5 | 0 | 0 | 66,210 / 20,301 | 5 min 7 s / 0.3 GB |
| Great Britain ¹ | 421,753 | 12: `relation_member` 7, `ring_not_closed` 3, `missing_way` 1, `old_style_marked_member` 1 | 0 | 0 | 1,352,306 / 186,991 | 7 min 31 s / 4.7 GB |
| Germany ¹ | 738,657 | 86: `missing_way` 70, `relation_member` 13, `no_way` 1, `old_style_marked_member` 1, `ring_not_closed` 1 | 0 | 0 | 2,845,760 / 609,523 | 14 min 51 s / 9.4 GB |
| **six** | | **127** | **0** | **0** | | |

No warning carries a coordinate. PostGIS drew every area the reader took whole, and no way carrying a key failed to build, so on these files the two classes the second decision added skip nothing. The rule matters for other cuts and other countries.

¹ Through a scratch writer that also indexes its staging lines. With the writer as built, Great Britain and Germany were still writing after 82 and 113 minutes and were cancelled. Its area insert scans every staged line once for each area, which is quadratic (#309). The index changes how long the load takes, not what it writes. Germany needs about 9.4 GB of memory to load.
