-- IRREVERSIBLE loss of derived outlines and seals. Reapply and reload the full file.
BEGIN;
DROP TABLE IF EXISTS public.parking_area;
DROP FUNCTION IF EXISTS public.invalidate_parking_publication();
DROP TABLE IF EXISTS public.parking_publication;
DROP FUNCTION IF EXISTS public.check_parking_publication();
COMMIT;
