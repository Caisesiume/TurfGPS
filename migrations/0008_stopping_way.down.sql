-- Discards derived road evidence. Restore by reapplying and reloading the PBF.
BEGIN;
DROP TABLE IF EXISTS public.stopping_way;
COMMIT;
