-- Destructive. Removes derived heights. Keep shared extensions installed.
BEGIN;
DROP TABLE IF EXISTS public.elevation_block;
DROP FUNCTION IF EXISTS public.elevation_in_database(public.raster);
COMMIT;
