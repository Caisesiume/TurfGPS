-- === Part A — one durable timestamp, independent of the feed cursor =========
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

DO $$
DECLARE
    recorded timestamptz;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF (SELECT count(*) FROM information_schema.columns
         WHERE table_schema = 'public' AND table_name = 'zone_feed_success'
           AND is_nullable = 'NO'
           AND (column_name, data_type) IN (('singleton', 'boolean'),
                                            ('completed_at', 'timestamp with time zone'))) <> 2 THEN
        RAISE EXCEPTION 'zone_feed_success has unexpected columns or nullability';
    END IF;

    INSERT INTO public.zone_feed_success (completed_at) VALUES ('epoch')
    ON CONFLICT (singleton) DO UPDATE SET completed_at = excluded.completed_at;
    INSERT INTO public.zone_feed_success (completed_at) VALUES (now())
    ON CONFLICT (singleton) DO UPDATE SET completed_at = excluded.completed_at;
    SELECT completed_at INTO STRICT recorded FROM public.zone_feed_success;
    IF recorded IS DISTINCT FROM now() THEN
        RAISE EXCEPTION 'success timestamp did not advance, got %', recorded;
    END IF;

    BEGIN
        INSERT INTO public.zone_feed_success VALUES (false, now());
        RAISE EXCEPTION 'accepted a second feed success row';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END
$$;
ROLLBACK;
