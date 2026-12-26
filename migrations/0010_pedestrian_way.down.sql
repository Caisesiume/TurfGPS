-- Stop the new loader and reader first. Discards derived walking evidence.
BEGIN;
DROP TABLE IF EXISTS public.pedestrian_way;
COMMIT;
