-- #403. Existing and older writers lack the full service tag families.
-- Leave their revision NULL. Only a new guarded file load can set it.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;
ALTER TABLE public.osm_extract_load ADD COLUMN IF NOT EXISTS service_tags_revision integer;
COMMIT;
