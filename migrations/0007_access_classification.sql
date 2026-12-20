-- #302, RD-088. A matching PBF hash alone cannot identify the area rules.
-- Existing loads and inserts from older writers must retain NULL. Never
-- backfill this column or give it a default. Only a guarded reload certifies
-- a revision. The current row and its skip history remain the guard baseline.
-- Rollback loses revision evidence only. See docs/DEPLOYMENT.md, The tile build.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

ALTER TABLE public.osm_extract_load
    ADD COLUMN IF NOT EXISTS classification_revision text COLLATE "C";

DO $$
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
         WHERE table_schema = 'public' AND table_name = 'osm_extract_load'
           AND column_name = 'classification_revision' AND data_type = 'text'
           AND is_nullable = 'YES' AND column_default IS NULL
           AND is_generated = 'NEVER' AND collation_name = 'C'
    ) THEN
        RAISE EXCEPTION 'expected nullable classification_revision text COLLATE "C" without a default';
    END IF;
END
$$;
COMMIT;
