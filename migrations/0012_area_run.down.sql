-- Destructive only of derived RD-106 evidence. Reapply and reload to rebuild.
BEGIN;
DROP FUNCTION IF EXISTS public.publish_area_runs(bigint);
DROP FUNCTION IF EXISTS public.area_run_consistent(geometry, geography);
DROP TABLE IF EXISTS public.area_run_publication;
DROP TABLE IF EXISTS public.area_run_unknown;
DROP TABLE IF EXISTS public.area_run_part;
DROP FUNCTION IF EXISTS public.invalidate_area_runs();
DROP INDEX IF EXISTS public.area_run_marked_gist;
COMMIT;
