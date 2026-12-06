# ADR-0009 — An area the loader cannot read whole is skipped with a warning, and the load continues

**Status:** accepted — 2026-12-06, by the Owner on PR #306 ([#issuecomment-7458594087](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7458594087), the lead's record of the Owner's answer to its AskUserQuestion); in force from the merge of the PR that adds it, which the Owner merges.
**Source:** the lead's question, [#issuecomment-7457657217](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7457657217), and the six-country count it rests on, [#issuecomment-7457647168](https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7457647168). Where this record and those comments differ, the comments are the Owner's and this record is the defect.
**Relation:** supersedes, for area features only, the rule of `Architecture.md § Loading from the extract the tiles are built from` that a feature lost on load fails the load, which #253 (PR #296) applied to areas and #301 extended to old-style area relations (`DECISIONS.md § RD-087`, `§ RD-093`). Leaves ADR-0008 standing: the markings are still read from PostGIS and every car leg is still checked against them. A way, a barrier or a barrier's way that cannot be loaded still fails the load, and so does an area the reader took whole and PostGIS drew no row for. The requirement record for the change (`FR-128`, `DECISIONS.md`) is the analyst's and follows this record.

## Context

`FR-128` (#253) refuses a driving leg through an area the map data marks private or access-restricted. The loader (`service/internal/accessload`) reads those areas from the extract the tiles are built from. Until this record, any area it could not read whole failed the whole load, so that a marked area was never read as unmarked because the loader could not draw it. There were two families of such areas:

- **An area relation carrying an access key that cannot be drawn** (#253): it names a relation, names no way, names a way or a node the file does not hold, or names ways that do not close into rings, or a closed way has too few nodes to enclose anything.
- **An old-style area relation** (#301): a relation carrying no key that defines a feature, whose marking sits on a member way that is neither an area nor a road, or one that names a relation or a way the file does not hold, so that the marking cannot be checked.

The count on PR #306 read the Geofabrik extracts of 2026-12-05 for the six countries of `Architecture.md § D5` with the real reader and with a copy of its rules. **Five of the six fail to load:** Sweden, Norway, Finland, Germany and Great Britain. They fail on `main` too, through #253's rules alone. Only Denmark loads. Across the six files, 17 old-style relations name a relation, 73 name a way the file does not hold, and 2 carry the marking on a member that is no road. Among the relations carrying a key, 7 name a relation, 1 names no way and 6 name a missing way. Most of the missing ways are cut off by the extract's edge, and most relations naming a relation are wrapper relations with only a `name`. Failing the load therefore made the system unusable in most of the countries it is meant for. The Owner's goal is to be as compatible with all countries as possible.

The lead's recommendation was to **fail closed locally**: mark every member way of an unreadable relation and refuse legs crossing its extent, so the load continues and no marking is lost. The question set it against **skip them, log a warning**, described to the Owner as "Every country loads, but a private area we couldn't read becomes routable. Not recommended: unsafe."

## Decision

The Owner chose, against the lead's recommendation, verbatim: **"Skip them, log a warning"**.

What is now true:

- **D1 — An area the loader cannot read whole is skipped, and the load continues.** That covers each class above: an old-style relation with a marked member that is no road, one naming a relation, one naming a way the file does not hold, and a relation carrying a key that names a relation, names no way, names a way or node the file does not hold, has a member way of fewer than two nodes, or whose ways do not close into rings. It also covers a closed way of fewer than three distinct nodes. Its area is not stored in `access_area`.
- **D2 — Every way keeps its own marking.** A way carrying any of the twelve access keys is in `access_way` with its own values whether or not an area it belongs to is skipped. Only the area's fill is lost.
- **D3 — Each skipped area is logged once, as a warning.** The warning names the area's OSM type and id, the reason and the member it concerns, and no coordinate. An area with several reasons is warned of once, by the first found.
- **D4 — The skips are counted with the load.** The loader's summary line, logged when the load is current, carries the count of skipped areas in total and by reason (`areas_skipped`). The count of areas the load record holds is the count of areas read whole, so the writer's check that every area read is drawn still holds.

## Consequences

**Obliged:**

- `Architecture.md § Loading from the extract the tiles are built from` and `§ What the tables hold` state the skip, and the reader's code and tests follow it (PR #306).
- A requirement record for the narrowed reach of `FR-128`, by the analyst.
- The production extract is still cut so that multipolygons stay whole (#304), which keeps the number of skipped areas low. An operator reads the skip count of each load.

**Given up, stated rather than implied:**

- **A marked area the loader could not read is routable.** A leg through a private or access-restricted area whose relation names a relation, lost a way at the extract's edge, or is drawn by the older tagging is not refused by the area. It is refused only where it runs along a marked way or past a marked barrier. This is the outcome the question named unsafe, and the Owner accepted it so that every country loads. `Architecture.md § The route check` still refuses every leg crossing an area the table holds.
- **The fail-closed guarantee of a feature lost on load holds for ways and barriers only.** For areas, a warning and a count replace it. Nothing stops planning on a load that skipped areas.
- **The old-style guard is a warning only.** It no longer protects a route from an old-style area. It tells the operator where the marking was read as a way's.

**Reversibility: high.** The change is in the reader alone, with no schema change. Returning to failing the load, or moving to the lead's fail-closed-locally option, is a change to the reader and a new decision.
