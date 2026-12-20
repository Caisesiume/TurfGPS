-- Disposable copy only. Neither a legacy writer nor a matching SHA can
-- confer the new classification. Use non-current rows and roll both back.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

DO $$
DECLARE
    legacy text;
    revised text;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    INSERT INTO public.osm_extract_load
        (extract_sha256, way_features, way_rows, barrier_features, barrier_rows,
         barrier_way_rows, way_exit_rows, areas_skipped, ways_skipped)
    VALUES (repeat('a',64), 1, 1, 0, 0, 0, 0, 2, 1)
    RETURNING classification_revision INTO legacy;

    INSERT INTO public.osm_extract_load
        (extract_sha256, way_features, way_rows, barrier_features, barrier_rows,
         barrier_way_rows, way_exit_rows, classification_revision)
    VALUES (repeat('a',64), 1, 1, 0, 0, 0, 0, 'RD-088')
    RETURNING classification_revision INTO revised;

    IF legacy IS NOT NULL OR revised IS DISTINCT FROM 'RD-088' THEN
        RAISE EXCEPTION 'expected legacy NULL and explicit RD-088, got % and %', legacy, revised;
    END IF;
END
$$;
ROLLBACK;
