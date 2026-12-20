-- IRREVERSIBLE loss of revision evidence. Drain planning and stop loaders
-- before rollback. Reapplying 0007 requires another guarded reload.
BEGIN;
ALTER TABLE IF EXISTS public.osm_extract_load
    DROP COLUMN IF EXISTS classification_revision;
COMMIT;
