-- Disposable copy only. Check the lookup key and raw pedestrian qualifiers.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;
DO $$
DECLARE
    stored jsonb;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF (SELECT count(*) FROM information_schema.columns
        WHERE table_schema='public' AND table_name='pedestrian_way' AND is_nullable='NO'
          AND ((column_name IN ('way_id','load_id') AND data_type='bigint')
            OR (column_name='tags' AND data_type='jsonb'))) <> 3 THEN
        RAISE EXCEPTION 'unexpected pedestrian_way schema';
    END IF;
    IF EXISTS (SELECT FROM pg_trigger WHERE tgrelid='public.pedestrian_way'::regclass
                AND NOT tgisinternal AND pg_get_triggerdef(oid) IS NOT NULL) THEN
        RAISE EXCEPTION 'unexpected pedestrian_way trigger';
    END IF;
    INSERT INTO public.pedestrian_way (way_id, load_id, tags)
    VALUES (-1, 1, '{"highway":"path","foot":"yes","access":"private","foot:conditional":""}');
    SELECT tags INTO STRICT stored FROM public.pedestrian_way WHERE way_id = -1 AND load_id = 1;
    IF stored->>'foot:conditional' IS DISTINCT FROM '' OR stored->>'access' IS DISTINCT FROM 'private' THEN
        RAISE EXCEPTION 'pedestrian qualifiers lost';
    END IF;
    BEGIN
        INSERT INTO public.pedestrian_way VALUES (-1, 2, stored);
        RAISE EXCEPTION 'two publications for one way';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.pedestrian_way VALUES (-2, 1, '{}');
        RAISE EXCEPTION 'accepted missing highway';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END
$$;
ROLLBACK;
