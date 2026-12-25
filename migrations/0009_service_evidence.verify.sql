-- Disposable copy only. Existing rows need no backfill or new constraint.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;
DO $$
DECLARE
    legacy integer;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF NOT EXISTS (SELECT FROM information_schema.columns
        WHERE table_schema='public' AND table_name='osm_extract_load'
          AND column_name='service_tags_revision' AND data_type='integer'
          AND is_nullable='YES' AND column_default IS NULL) THEN
        RAISE EXCEPTION 'expected nullable service revision without a default';
    END IF;
    INSERT INTO public.osm_extract_load
        (extract_sha256, way_features, way_rows, barrier_features, barrier_rows,
         barrier_way_rows, way_exit_rows, classification_revision)
    VALUES (repeat('a',64), 1, 1, 0, 0, 0, 0, 'RD-088')
    RETURNING service_tags_revision INTO legacy;
    IF legacy IS NOT NULL THEN
        RAISE EXCEPTION 'legacy loader acquired new service evidence';
    END IF;
END
$$;
ROLLBACK;
