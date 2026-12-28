# Migrations

DDL for the single PostgreSQL/PostGIS store of `Architecture.md § D4`. One
numbered migration per reviewable change, each with a rollback beside it.

`migrations/` is a peer directory alongside `service/`, `web/` and `docs/`, in
the sense `Architecture.md § D8` gives that word. It is deliberately not inside
`service/`: the database is a data-plane component in its own right per
`DEPLOYMENT.md`, migrations are never applied by the service and never at boot,
and nothing here is compiled into the Go module.

## Files

`0012_area_run.sql` follows `0011_elevation.sql` and is required before
upgrading the access loader or reader. Existing loads gain no RD-106 graph
until a guarded file reload publishes a new load. Follow the upgrade and
pre-swap checks in [DEPLOYMENT.md](../docs/DEPLOYMENT.md).

`0011_elevation.sql` installs the PostGIS raster extension and creates
the empty elevation block store and GiST index. Rollback drops derived
data and leaves the shared extension. See `docs/DEPLOYMENT.md` before use.

`0010_pedestrian_way.sql` creates an empty lookup for pedestrian evidence
(#419). No existing table is altered. Rehearse on a disposable copy before
upgrading the loader as described in `docs/DEPLOYMENT.md`.

`0008_stopping_way.sql` creates a separate lookup by OSM way ID for
stopping evidence (#399). No existing table is altered. Rehearse on a
disposable copy and follow `docs/DEPLOYMENT.md` before using the new loader.

| File | What it is |
|---|---|
| `NNNN_name.sql` | the forward migration; one transaction unless a statement forbids it |
| `NNNN_name.down.sql` | its rollback, written at the same time and reviewed with it |
| `NNNN_name.verify.sql` | the assertions that make the migration falsifiable |
| `NNNN_name.density.csv` | where present, the per-cell zone counts its verify file weights a synthetic load by; counts only, no zone data |

`0001_zone_store.sql` creates the synced zone store: `zone`, the `zone_incoming`
staging table, `sync_run`, one index on `zone` and two on `sync_run`.

`0002_zone_feed.sql` creates the zone feed's own state (#232):
`zone_feed_state`, the one row holding the latest feed time processed, and
`zone_feed_refusal`, the record of each feed item the copy could not store. It
touches nothing 0001 created. The zones the feed carries reach `zone` through
the INSERT of `Architecture.md § The sync write path`, mapped as
`§ The zone ingest field mapping` below says; an id `zone` already holds is
left untouched, because a feed item is the zone as created (#238).

`0003_access_markings.sql` creates the access-marking tables of
`Architecture.md § The access-marking tables` (#255, ADR-0008): `access_way`,
`access_barrier`, `access_barrier_way`, `access_way_exit`, `access_area` and the
load record `osm_extract_load`; the rule, `access_marked` and
`access_feature_marked`, which each feature table's generated `marked` column
calls; and the route check, `access_crossings`, the one statement
`internal/accessstore` serves. It touches nothing 0001 or 0002 created. The
tables are filled by `turfgps load-access-markings` from the extract the tiles
are built from, never by a migration; `access_area` takes the closed ways and the
multipolygon and boundary relations that are areas and carry the keys
(`Architecture.md § What the tables hold`), drawn as they are loaded (#253), and
the load record counts them. A change to the rule is a change to a safety
rule.

`0004_access_run.sql` creates the two statements the run at a location the user
entered is measured by (#248, `FR-126`): `access_run_network`, every marked way
reachable from the location's way over marked ways sharing a node, with each
segment's length and its exits, and `access_run_points`, where a leg's points
lie on the ways the tables hold. `internal/accessstore` takes the least run and
the leg's own run from those numbers. It creates no table and alters nothing
0001 to 0003 created; a change to what the network takes is a change to the
bound a marked leg is held to.

`0006_zone_feed_success.sql` records the most recent committed feed batch
(#35, FR-034). Even an empty response or a batch of refusals counts once it
commits. A successful poll can precede the first feed item, so this row lives
separately from 0002's cursor. Existing copies start with unknown feed age.
Both workers use the database transaction start as a conservative completion
stamp. Apply 0006 before running the new planner or feed worker. Roll the
service back first if reverting. The down script loses the success stamp
irreversibly and preserves the cursor, refusals and zones.

## Changing the access-marking rule

A migration that changes `access_marked` or `access_feature_marked` **must
require a full reload before planning resumes** (#267, FR-125). Every stored
`marked` in `access_way`, `access_barrier` and `access_area` must agree with
the new rule. PostgreSQL 17, the version CI runs, computes a
[stored generated column on write](https://www.postgresql.org/docs/17/ddl-generated-columns.html)
and [stores the result on disk](https://www.postgresql.org/docs/17/sql-createtable.html).
[Replacing a function definition](https://www.postgresql.org/docs/17/sql-createfunction.html)
doesn't rewrite those rows. A newly restricted way can still read as unmarked.

Drain planning and stop loaders before changing the rule. Follow the guarded
reload in [the tile build](../docs/DEPLOYMENT.md#the-tile-build) with the
same extract as the tiles, even if its hash is unchanged. This also rebuilds
`access_way_exit`, which depends on the markings. Keep planning disabled
until the reload and verification succeed. The same applies on rollback.

In the migration's verify file, include `\i migrations/access_marked.verify.sql`
on its own line. Run from the repository root with `ON_ERROR_STOP=1` on a
loaded copy. Part G of `0003_access_markings.verify.sql` exercises this check.
The include compares each row with `access_feature_marked` on that row's
twelve keys and names the first table with a mismatch. Empty tables pass,
so the check alone cannot establish that the reload succeeded.

## Applying one

**No agent applies a migration.** Application is a deliberate act by an
authorised operator after PR approval and explicit human authorisation, per
`postgis-migration-protocol`. Migrations are not applied at boot, and this
repository's own tooling applies them only to the throwaway PostGIS of CI's
`migrations` job (`scripts/db/migrate-verify.sh`, #153, and the scratch database
the `postgis`-tagged Go tests run against, #27), never to a lasting database.

```
psql -v ON_ERROR_STOP=1 -f migrations/0001_zone_store.sql
psql -v ON_ERROR_STOP=1 -f migrations/0001_zone_store.verify.sql
psql -v ON_ERROR_STOP=1 -f migrations/0002_zone_feed.sql
psql -v ON_ERROR_STOP=1 -f migrations/0002_zone_feed.verify.sql
psql -v ON_ERROR_STOP=1 -f migrations/0003_access_markings.sql
psql -v ON_ERROR_STOP=1 -f migrations/0003_access_markings.verify.sql
psql -v ON_ERROR_STOP=1 -f migrations/0004_access_run.sql
psql -v ON_ERROR_STOP=1 -f migrations/0004_access_run.verify.sql
psql -v ON_ERROR_STOP=1 -f migrations/0005_access_load_skips.sql
psql -v ON_ERROR_STOP=1 -f migrations/0005_access_load_skips.verify.sql
psql -v ON_ERROR_STOP=1 -f migrations/0006_zone_feed_success.sql
psql -v ON_ERROR_STOP=1 -f migrations/0006_zone_feed_success.verify.sql
```

Continue the same sequence for each subsequent migration in numerical order
through 0012 before running the updated access loader.
Run the 0012 verifier only in a disposable local or CI database. It isolates
its fixture inside a transaction, takes exclusive locks and rolls back,
including on a copy that already has a current load.

The verify script runs second and is not optional. `CREATE INDEX` succeeding
proves nothing about whether the planner uses the index, and `CREATE TABLE IF
NOT EXISTS` succeeding proves nothing about the shape of a table that already
existed.

## State of proof

**Executed on throwaway instances only.** CI's `migrations` job applies numbered
migrations to an ephemeral PostGIS on every pull request, runs each verify file part
by part and each rollback twice, and checks for residue. Nothing here has been applied to
a database that outlives that job. CI's `valhalla` job also applies them to a
PostGIS of its own and loads the committed test extract into 0003's tables
(#255).

**0003's EXPLAIN evidence** is part F of its verify file: the route check over a
synthetic load of 200,000 ways, which fails on a sequential scan of any table
the check reads, on a plan naming no one of the four indexes it uses, and on a
plan in which the check's function was not inlined. **0004's** is part C of its
verify file: the run's network and points over a synthetic load of 200,000
ways in chains, which fails on a sequential scan of `access_way` or
`access_way_exit`, on a plan naming none of `access_way_pkey`,
`access_way_nodes_gin` and `access_way_exit_pkey`, and on a function not
inlined. `access_way_geom_gist` serves the stopping-position checks of #256
and stays unproven until that story's queries are EXPLAINed.

**Two conditions in `Architecture.md § What is unproven` bear on this
migration.** Item 1 asks for `EXPLAIN (ANALYZE, BUFFERS)` against a loaded copy
for Q1 and Q2; Q3 reads the plan table this migration does not create, and its
`EXPLAIN` is owed by the migration that does. Part E of
`0001_zone_store.verify.sql` fills an empty copy with 154,845 synthetic zones,
weighted by the real density of `data/zones-dump-2025-01-04.json` on a
0.1-degree grid (`0001_zone_store.density.csv`), so its probe corridor returns
rows. It prints both plans and fails on either one that scans `zone`
sequentially. Within a cell the spread is even, not real. Part E carries
no `sync_run` query, so the two indexes on `sync_run` stay unproven, as stated
above them in `0001_zone_store.sql`. Item 2 asks whether PostgreSQL accepts this
table's generated column as `STORED` at all; there is no instrument for it
beyond the apply, which either succeeds or does not.

## The zone ingest field mapping

What the sync worker reads out of one record of the all-zones response recorded
under `Architecture.md § Retrieving zones`, and where it puts it. Every row of
`zone_incoming` is one record of that response; the merge into `zone` is the
statement in `Architecture.md § The sync write path`.

**The zone feed (#232) uses this mapping unchanged.** A feed item is
`{"type":"zone","time":…,"zone":{…}}`, and its `zone` object is mapped by the
same code onto the same fourteen columns, staged in a session-private table of
`zone_incoming`'s shape, and inserted by the same INSERT … SELECT — only where
`zone` lacks the id. A feed item's zone
also carries `dateLastTaken` — observed live on 20 October 2026, never on the
all-zones response — and it is dropped as every unknown key is, which is
`FR-026`'s obligation on this mapping. What differs is that a feed item the copy
cannot store is refused on its own and recorded in `zone_feed_refusal`, rather
than refusing the whole response; `service/internal/zonesync/feed.go` says
which items those are.

**Nullability here is the schema's fact and is enforced by the DDL. Why a field
is nullable is a measurement, and its home is
`Architecture.md § Retrieving zones` and
`Architecture.md § The region hierarchy is not a tree`** — the short
version is that a field absent from a substantial fraction of real records
cannot be `NOT NULL` without the sync rejecting responses that are perfectly
ordinary.

| Response field | Column | Type | Null | Note |
|---|---|---|:--:|---|
| `id` | `id` | `integer` | no | primary key, and the conflict target of the merge |
| `name` | `name` | `text` | no | **not** unique-constrained; the id is the key and the name is a label |
| `latitude` | `latitude` | `double precision` | no | stored as sent; also the Y ordinate of `geom` |
| `longitude` | `longitude` | `double precision` | no | stored as sent; also the X ordinate of `geom` |
| `dateCreated` | `date_created` | `timestamptz` | no | mutable upstream; refreshed on every run, never insert-only |
| `totalTakeovers` | `total_takeovers` | `integer` | no | **not** `smallint` — the observed maximum does not fit |
| `takeoverPoints` | `takeover_points` | `smallint` | no | |
| `pointsPerHour` | `points_per_hour` | `smallint` | no | |
| `type.id` | `type_id` | `smallint` | **yes** | absent on most records; absence is the ordinary case, never an anomaly |
| `type.name` | — | — | — | **not stored.** One name per id, no disagreement anywhere in the corpus; the id carries everything |
| `region.id` | `region_id` | `smallint` | no | |
| `region.name` | `region_name` | `text` | no | for a country that Turf has not subdivided, this holds the country's own name |
| `region.country` | `region_country` | `text` | **yes** | a two-letter code, and only for the countries Turf subdivides |
| `region.area.id` | `area_id` | `integer` | **yes** | absent for two unrelated reasons; see the section cited above |
| `region.area.name` | `area_name` | `text` | **yes** | |

The rows above flatten the `region` and `type` objects; the response's own field
list, and which of them are objects, is in `Architecture.md § Retrieving zones`.
Fourteen of the flattened fields map to the fourteen columns of `zone_incoming`,
and `type.name` maps to nothing. The remaining three columns of `zone` come from
nowhere in the response:

| Column | Written by | When |
|---|---|---|
| `geom` | PostgreSQL | never by the worker — it is `GENERATED ALWAYS ... STORED` |
| `first_seen_at` | the merge | on insert only, and never updated afterwards |
| `last_changed_at` | the merge | on insert and on every update, from the run's `completed_at` |

### Four things the mapping fixes that a reader might otherwise decide

**`geom` is never written by the worker.** It is a generated column, so an
`INSERT` naming it is an error rather than an override. The **point's** axis
order lives in DDL, in one line, and the write path has no opportunity to build
the point wrongly — which is the whole reason it is a generated column and not a
trigger or an application concern.
`Architecture.md § Geometry, SRID, and the coordinate guard`.

That is the point's construction, and it is not the whole of the axis question —
which is why this item runs to two paragraphs and the heading above still counts
four. Which *value* reaches which of the two columns is decided a second time, in
the write path: `zoneColumns` in `service/internal/syncstore/syncstore.go` pairs
each column with the field it is loaded from, and a crossed pair there leaves
`geom` agreeing with its own columns exactly as before. Neither this migration
nor its verification detects it — including the `ST_X`/`ST_Y` assertion, which
passes under one. What pins it is `TestEveryColumnIsLoadedFromItsOwnField` in
`service/internal/syncstore/columns_test.go`, and the reasoning is that file's
header.

**`region` and `type` are flattened, not normalised.** There is no `region`
table, no `area` table and no `country` dimension, and there cannot be one built
from this feed: `Architecture.md § The region hierarchy is not a tree` records
the three measured facts that kill the obvious normalisation, one of which
fails its precondition audit against real data today. The columns are
denormalised onto the zone row, and what would have been foreign keys are
assertions the sync counts and reports rather than constraints that abort it.

**Every field is refreshed on every run, including the ones that look
constant.** A write path that skips fields it assumes constant carries silent
staleness, and for the coordinates it carries silent spatial error. The merge in
`Architecture.md § The sync write path` refreshes all fourteen and compares with
`IS DISTINCT FROM` rather than `<>`, because four of them are nullable and `<>`
yields NULL rather than true when either side is — so an update that should fire
silently does not.

**There is no column for ownership, and adding one is the failure this schema
guards against.** `currentOwner` and `dateLastTaken` are absent from every
record the sync reads, and they are round-scoped: a synced table that acquired
one would acquire a round-rollover problem it does not currently have. Part A of
the verify script asserts the column set in **both** directions for exactly this
reason — a test that asserts these columns exist cannot fail when a column is
added, and a column being added is the event.
`Architecture.md § The two absences, and the test that keeps them absent`.

**What this store may *not* carry is not settled here.** `FR-020` and `FR-026`
are another story's, and they are inspected against this artefact rather than
decided by it.

## Recording a run

`sync_run` is the only durable record of what the sync has done. Both the
`outcome` vocabulary and the two-write sequence a run is recorded by — the row
inserted at the start, updated once at whatever end the run reaches — are
`Architecture.md § The sync write path`'s, and the columns the second write fills
are the table's own in `0001_zone_store.sql`. The vocabulary is enforced by a
`CHECK` there. **None of that is restated here**, and it was: this section
carried its own copy of the sequence, which is a second home that would have gone
stale with nothing in this file moving to notice it.

**What this file adds is an obligation on the worker rather than a description of
the sequence.** The worker must actually make both writes, and must make the
second one on **every** path out — including the ones it did not plan for. That
is the half a schema cannot enforce: nothing in the DDL can require a row to be
updated, so a run that ends without its second write leaves a record the table
happily accepts and no reader can tell from a run that died.

`0001_zone_store.verify.sql` proves the schema's half of that in part B, which
CI's `migrations` job runs, per `§ State of proof` above: it inserts a row for
each outcome carrying nothing but a start instant and rolls each one back. If
any of those inserts is refused, a run that failed before it received anything
cannot be recorded, and the assertion says so by name.

**Absence is recorded and never acted on.** Ids present in `zone` and missing
from the response go into `absent_ids`, and nothing is deleted on the strength
of them. `Architecture.md § Absence is recorded and never acted on` carries the
asymmetry that decides it: zone deletion has never been observed, while a
truncated response has, and a delete-on-absence rule turns the second into a
half-empty zone table sitting on the request path.

**Serialise against a migration, not merely against another run.** Both the
sync and any later migration take a `pg_advisory_lock` on a well-known key, per
`Architecture.md § Migrating against a running sync`. That turns *hope the table
is idle* into a guarantee, and it costs one line in each.
