-- Removes service evidence provenance. Reapply and reload to restore.
BEGIN;
ALTER TABLE public.osm_extract_load DROP COLUMN IF EXISTS service_tags_revision;
COMMIT;
