-- Irreversible loss of parking evidence. Reload the extract after reapplying.
BEGIN;
ALTER TABLE public.stopping_way DROP COLUMN IF EXISTS parking_nodes;
DROP FUNCTION IF EXISTS public.valid_parking_nodes(jsonb);
COMMIT;
