-- #276. Disposable CI database only.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

SELECT column_name, udt_name, is_nullable, column_default FROM information_schema.columns
WHERE table_schema='public' AND table_name='stopping_way' ORDER BY ordinal_position;
SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='public.stopping_way'::regclass;
SELECT pg_get_triggerdef(oid) FROM pg_trigger WHERE tgrelid='public.stopping_way'::regclass;

\if :{?parking_upgrade}
DO $$
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF NOT EXISTS (SELECT FROM public.stopping_way WHERE way_id=276 AND load_id=17
                   AND tags='{"highway":"service","maxspeed":"30"}' AND parking_nodes IS NULL) THEN
        RAISE EXCEPTION '0014 changed legacy way evidence or certified unchecked parking';
    END IF;
END $$;
\endif

DO $$
DECLARE
    valid jsonb := '[
        {"id":9007199254740993,"latitude":59.1234567,"longitude":18.7654321,"restricted":false},
        {"id":9223372036854775807,"latitude":-90,"longitude":180,"restricted":true},
        {"id":1,"latitude":90,"longitude":-180,"restricted":false}]';
    stored jsonb;
    invalid jsonb;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    INSERT INTO public.stopping_way(way_id,load_id,tags)
    VALUES (-276,17,'{"highway":"service"}') RETURNING parking_nodes INTO stored;
    IF stored IS NOT NULL THEN RAISE EXCEPTION 'unchecked way acquired evidence'; END IF;
    UPDATE public.stopping_way SET parking_nodes='[]' WHERE way_id=-276 RETURNING parking_nodes INTO stored;
    IF stored IS DISTINCT FROM '[]'::jsonb THEN RAISE EXCEPTION 'lost checked absence'; END IF;
    UPDATE public.stopping_way SET parking_nodes=valid WHERE way_id=-276 RETURNING parking_nodes INTO stored;
    IF stored IS DISTINCT FROM valid OR stored->0->>'id' IS DISTINCT FROM '9007199254740993' THEN
        RAISE EXCEPTION 'lost exact parking evidence';
    END IF;
    FOR invalid IN
        SELECT value FROM jsonb_array_elements('[null,{},1,[null],["node"],[{}]]')
        UNION ALL
        SELECT valid || jsonb_build_array((valid->0) - key) FROM jsonb_object_keys(valid->0) AS keys(key)
        UNION ALL
        SELECT valid || jsonb_build_array((valid->0) || patch)
        FROM jsonb_array_elements('[
            {"id":0},{"id":-1},{"id":1.5},{"id":1.0},{"id":"1"},{"id":9223372036854775808},
            {"latitude":90.00000000000000001},{"latitude":-91},{"latitude":"NaN"},
            {"longitude":181},{"longitude":-180.00000000000000001},{"longitude":null},
            {"restricted":"false"},{"restricted":null},{"extra":true}]') AS patches(patch)
    LOOP
        BEGIN
            UPDATE public.stopping_way SET parking_nodes=invalid WHERE way_id=-276;
            RAISE EXCEPTION 'accepted malformed parking evidence %', invalid;
        EXCEPTION WHEN check_violation THEN NULL;
        END;
    END LOOP;
END $$;
ROLLBACK;
