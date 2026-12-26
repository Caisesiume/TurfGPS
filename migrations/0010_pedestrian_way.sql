-- #419. Derived data only, initially empty. No change to existing rows.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;
CREATE TABLE IF NOT EXISTS public.pedestrian_way (
    way_id bigint PRIMARY KEY,
    load_id bigint NOT NULL,
    tags jsonb NOT NULL CHECK (jsonb_typeof(tags) = 'object' AND tags ? 'highway'
        AND jsonb_typeof(tags->'highway') = 'string')
);
COMMIT;
