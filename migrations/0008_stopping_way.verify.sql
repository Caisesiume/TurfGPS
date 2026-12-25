-- Disposable copy only. Check the point lookup key and raw qualifier preservation.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;
DO $$
DECLARE
    stored jsonb;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF (SELECT count(*) FROM information_schema.columns
        WHERE table_schema='public' AND table_name='stopping_way' AND is_nullable='NO'
          AND ((column_name IN ('way_id','load_id') AND data_type='bigint')
            OR (column_name='tags' AND data_type='jsonb'))) <> 3 THEN
        RAISE EXCEPTION 'unexpected stopping_way schema';
    END IF;
    IF EXISTS (SELECT FROM pg_trigger WHERE tgrelid='public.stopping_way'::regclass
                AND NOT tgisinternal AND pg_get_triggerdef(oid) IS NOT NULL) THEN
        RAISE EXCEPTION 'unexpected stopping_way trigger';
    END IF;
    INSERT INTO public.stopping_way (way_id, load_id, tags)
    VALUES (-1, 1, '{"highway":"service","motorroad:forward":"yes","maxspeed":"30 mph"}');
    SELECT tags INTO STRICT stored FROM public.stopping_way WHERE way_id = -1 AND load_id = 1;
    IF stored->>'motorroad:forward' IS DISTINCT FROM 'yes' OR stored->>'maxspeed' IS DISTINCT FROM '30 mph' THEN
        RAISE EXCEPTION 'road evidence lost';
    END IF;
    BEGIN
        INSERT INTO public.stopping_way VALUES (-1, 2, stored);
        RAISE EXCEPTION 'two publications for one way';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.stopping_way VALUES (-2, 1, '{}');
        RAISE EXCEPTION 'accepted missing road class';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END
$$;
ROLLBACK;
