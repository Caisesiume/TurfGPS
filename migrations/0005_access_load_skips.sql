-- 0005_access_load_skips.sql — what a load of the access markings skipped
--
-- Adds two columns to `osm_extract_load`: `areas_skipped`, the areas the load
-- skipped, and `ways_skipped`, the ways it skipped, each the total of the
-- counts by reason the loader logs (`docs/adr/ADR-0009-unreadable-areas-are-
-- skipped.md`, D7). It creates no table, no index and no rule, and alters
-- nothing else 0001 to 0004 created.
--
-- WHY. The mass-skip guard (the Owner's decision on PR #306,
-- https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7490451704,
-- ADR-0009): a load that skipped more features than its predecessor by more
-- than a configured margin is not made current. The next load compares with
-- its predecessor's record, the current load's or, where none is, that of the
-- load most recently made current (FR-145), so the record holds what it
-- skipped.
--
-- ----------------------------------------------------------------------------
-- A SAFETY PATH. The two columns feed the guard that keeps a load skipping many
-- more marked features from replacing the current one. The default below errs
-- strict: a row that does not state its counts reads as having skipped none,
-- which leaves the next load the least room.
-- ----------------------------------------------------------------------------
--
-- THE DEFAULT, 0, IS THE TRUE COUNT OF EVERY EARLIER ROW. Before ADR-0009 the
-- loader failed a load on every feature it now skips, so a load recorded
-- before this migration skipped none. The writer of ADR-0009 names both
-- columns on every row it writes (`service/internal/accessload/write.go`).
--
-- EXECUTED ON THROWAWAY INSTANCES ONLY. CI's `migrations` job applies it after
-- 0001 to 0004, runs `0005_access_load_skips.verify.sql` part by part and the
-- rollback twice; CI's `valhalla` job applies it to the PostGIS beside the
-- engine. It has not been applied to any database that outlives either job.
--
-- APPLY. By an authorised operator, deliberately, never at boot, per
-- `postgis-migration-protocol`, before the loader of ADR-0009 first runs:
--
--     psql -v ON_ERROR_STOP=1 -f migrations/0005_access_load_skips.sql
--
-- PRECONDITION AUDIT. None owed: the columns are added with a default every
-- row satisfies, and the CHECK is on the default.
--
-- ROLLBACK. `0005_access_load_skips.down.sql`, which drops the two columns.
-- With them gone the loader cannot record a load, so every load fails and the
-- current load stays current: the stricter state.
--
-- IRREVERSIBLE STEPS. The rollback loses the recorded counts. Nothing else.
--
-- IDEMPOTENCY. Each column is `ADD COLUMN IF NOT EXISTS`, and the check at the
-- end asserts the postcondition that clause cannot: that each column is a
-- `bigint`, not null, defaulting to 0 and refusing a negative count, so a
-- column left in another shape fails the apply rather than passing silently.

BEGIN;

SET LOCAL search_path = pg_catalog, public, pg_temp;

ALTER TABLE public.osm_extract_load
    ADD COLUMN IF NOT EXISTS areas_skipped bigint NOT NULL DEFAULT 0 CHECK (areas_skipped >= 0),
    ADD COLUMN IF NOT EXISTS ways_skipped  bigint NOT NULL DEFAULT 0 CHECK (ways_skipped >= 0);

-- --- the postcondition ------------------------------------------------------

DO $$
DECLARE
    c text;
BEGIN
    FOREACH c IN ARRAY ARRAY['areas_skipped', 'ways_skipped'] LOOP
        IF NOT EXISTS (
            SELECT 1
              FROM pg_attribute a
              JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
             WHERE a.attrelid = 'public.osm_extract_load'::regclass
               AND a.attname = c
               AND a.atttypid = 'bigint'::regtype
               AND a.attnotnull
               AND NOT a.attisdropped
               AND pg_get_expr(d.adbin, d.adrelid) IN ('0', '''0''::bigint')
        ) THEN
            RAISE EXCEPTION 'public.osm_extract_load.% is not a bigint, not null, defaulting to 0 — the column exists in another shape', c;
        END IF;

        IF NOT EXISTS (
            SELECT 1
              FROM pg_constraint k
             WHERE k.conrelid = 'public.osm_extract_load'::regclass
               AND k.contype = 'c'
               AND pg_get_constraintdef(k.oid) = 'CHECK ((' || c || ' >= 0))'
        ) THEN
            RAISE EXCEPTION 'public.osm_extract_load.% has no check refusing a negative count — the column exists in another shape', c;
        END IF;
    END LOOP;
END
$$;

COMMIT;
