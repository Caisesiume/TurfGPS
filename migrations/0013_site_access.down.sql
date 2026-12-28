-- IRREVERSIBLE: discards membership evidence and historical site counts.
-- Restore from backup to recover those counts. A reapply needs a guarded reload.
BEGIN;
DROP TABLE IF EXISTS public.access_site_member;
ALTER TABLE public.osm_extract_load
    DROP COLUMN IF EXISTS site_member_rows,
    DROP COLUMN IF EXISTS site_members_skipped;
COMMIT;
