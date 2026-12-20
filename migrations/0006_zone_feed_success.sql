-- #35, FR-034, RD-047. Even the first empty poll can succeed without
-- an item time. Keep 0002's cursor independent and never backfill from it.
-- New table only. Rollback with 0006_zone_feed_success.down.sql.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

CREATE TABLE IF NOT EXISTS public.zone_feed_success (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    completed_at timestamptz NOT NULL
);

COMMIT;
