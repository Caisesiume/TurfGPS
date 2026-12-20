---
name: postgis-migration-protocol
description: Use for any TurfGPS schema or DDL work on self-hosted PostgreSQL/PostGIS, including the first migration.
---

# PostGIS Migration Protocol

`Architecture.md § D4` assigns synced zones, OSM features and stored plans to one store. `Architecture.md § The schema` proposes the synced zone table and `PlanStore` schema. Review every migration from the first. Verify inherited assumptions on this stack.

## The sequence (no step is optional)

1. Inspect live state. Migration files can drift. Query `information_schema` / `pg_catalog` for columns and constraints and `SELECT pg_get_triggerdef(oid) FROM pg_trigger WHERE ...` for triggers.
2. Write idempotent DDL (`IF NOT EXISTS`, `ON CONFLICT`, guarded `DO $$` blocks). Document rollback and flag irreversible DDL prominently.
3. Before adding a constraint, audit live data. Record the query and result showing zero violations.
4. Test only on a restored dump or dedicated test database locally or in CI, never in production. Prove spatial index use with `EXPLAIN`. Successful `CREATE INDEX` alone proves nothing.
5. In a `DO` probe run `SET CONSTRAINTS ALL IMMEDIATE;` first. Otherwise the probe can pass before deferred constraint triggers fire at commit.
6. Apply in production only after PR approval and explicit human authorization. Re-run the audit and verify.
7. Record the copy run, precondition audit, apply output and post-apply verification in the PR.

## Standing schema facts

- Apply deliberately, never at boot. Fix Go column names to match SQL, never the reverse.
- Use PostGIS `geography`/`geometry` with explicit SRID and test a known distance. GeoJSON requires `[longitude, latitude]`. The prototype silently indexed `[latitude, longitude]` under `2dsphere`.
- Account for concurrent scheduled zone sync when locking the zone table. Sync never runs on a request path.
- Keep application guards primary for finite numbers. `PG NUMERIC` accepts `NaN` and `NaN >= 0` is true, so a nonnegative `CHECK` admits it.
