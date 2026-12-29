-- IRREVERSIBLE loss of derived parking evidence. Reapply and reload to restore.
BEGIN;
ALTER TABLE public.access_area
    DROP CONSTRAINT IF EXISTS access_area_parking_notice_check,
    DROP COLUMN IF EXISTS parking_outline,
    DROP COLUMN IF EXISTS parking_restricted;
-- PostgreSQL drops the dependent parking_outline GiST with the column.
COMMIT;
