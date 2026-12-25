-- #399. New optional evidence only. No backfill or change to existing loads.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;
CREATE TABLE IF NOT EXISTS public.stopping_way (
    way_id bigint PRIMARY KEY,
    load_id bigint NOT NULL,
    tags jsonb NOT NULL CHECK (jsonb_typeof(tags) = 'object' AND tags ? 'highway')
);
COMMIT;
