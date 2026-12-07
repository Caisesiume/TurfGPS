-- 0005_access_load_skips.down.sql — the documented rollback of 0005_access_load_skips.sql
--
-- It drops the two columns 0005 added to `osm_extract_load`, and nothing
-- else: no table, no row, nothing 0001 to 0004 created.
--
-- WITH THEM GONE NO LOAD IS RECORDED. The loader of ADR-0009 names both columns
-- on the row it writes, so every load fails and the current load stays
-- current: the stricter state, and not a way to let a load past the mass-skip
-- guard. The counts recorded are lost.
--
-- Applying this is a human's decision, taken with the same explicit
-- authorisation as the apply, per `postgis-migration-protocol`. No agent
-- applies it.
--
-- EXECUTED ON THROWAWAY INSTANCES ONLY. CI's `migrations` job runs it twice
-- after the verify file (`scripts/db/migrate-verify.sh`, #153).
--
--     psql -v ON_ERROR_STOP=1 -f migrations/0005_access_load_skips.down.sql

BEGIN;

SET LOCAL search_path = pg_catalog, public, pg_temp;

ALTER TABLE IF EXISTS public.osm_extract_load
    DROP COLUMN IF EXISTS ways_skipped,
    DROP COLUMN IF EXISTS areas_skipped;

COMMIT;
