-- Disposable database only. Verify the grid contract and exercise the index.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;
DO $$
DECLARE
    r raster := ST_AddBand(ST_MakeEmptyRaster(2, 1, 11, 58, 0.01, -0.01, 0, 0, 4326),
                           '32BF'::text, 0, -9999);
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF (SELECT count(*) FROM information_schema.columns
        WHERE table_schema='public' AND table_name='elevation_block' AND is_nullable='NO'
          AND ((column_name='id' AND data_type='bigint' AND is_identity='YES')
            OR (column_name='manifest_sha256' AND data_type='text')
            OR (column_name='rast' AND udt_name='raster'))) <> 3 THEN
        RAISE EXCEPTION 'unexpected elevation_block schema';
    END IF;
    IF EXISTS (SELECT FROM pg_trigger WHERE tgrelid='public.elevation_block'::regclass
                AND NOT tgisinternal AND pg_get_triggerdef(oid) IS NOT NULL) THEN
        RAISE EXCEPTION 'unexpected elevation_block trigger';
    END IF;
    BEGIN
        INSERT INTO public.elevation_block(manifest_sha256,rast) VALUES (repeat('1',64),ST_SetSRID(r,3857));
        RAISE EXCEPTION 'projected grid accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.elevation_block(manifest_sha256,rast) VALUES ('unknown',r);
        RAISE EXCEPTION 'invalid manifest accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END $$;

INSERT INTO public.elevation_block(manifest_sha256,rast)
SELECT repeat('1',64), ST_AddBand(ST_MakeEmptyRaster(2, 2, x, y, 0.5, -0.5, 0, 0, 4326),
                                  '32BF'::text, 0, -9999)
FROM generate_series(-60,60) x CROSS JOIN generate_series(1,80) y;
ANALYZE public.elevation_block;
DO $$
DECLARE
    plan json;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    EXECUTE $q$EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)
    SELECT id FROM public.elevation_block
     WHERE manifest_sha256=repeat('1',64)
       AND ST_ConvexHull(rast) && ST_SetSRID(ST_MakePoint(11.25,57.75),4326)$q$ INTO plan;
    RAISE NOTICE 'EXPLAIN %', plan;
    IF position('elevation_block_extent' IN plan::text)=0 OR (plan->0->'Plan'->>'Actual Rows')::int <> 1 THEN
        RAISE EXCEPTION 'missing elevation index lookup';
    END IF;
END $$;
ROLLBACK;
