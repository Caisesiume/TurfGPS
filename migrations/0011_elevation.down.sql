-- Destructive. Removes derived heights. Keep shared extensions installed.
BEGIN;
DROP TABLE IF EXISTS public.elevation_block;
COMMIT;
