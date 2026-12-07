-- 0005_access_load_skips.verify.sql — the assertions that make 0005 falsifiable
--
-- Run against a migrated copy, never against production:
--
--     psql -v ON_ERROR_STOP=1 -f migrations/0005_access_load_skips.verify.sql
--
-- Every assertion raises with a message naming what it found; a silent run is
-- a pass. It writes nothing that survives: each part inserts synthetic rows
-- inside a transaction it rolls back, which consumes values from the load
-- record's identity and leaves no row behind.
--
-- EXECUTED ON THROWAWAY INSTANCES ONLY, part by part, by CI's `migrations` job
-- (`scripts/db/migrate-verify.sh`, #153), after 0001 to 0005 are applied.
--
-- Part A  the two columns: a row that names them keeps them, a row that does not reads 0, a negative count is refused
-- Part B  the guard's read: the predecessor's skipped features, areas and ways together — the current load, else the load
--         most recently made current by loaded_at — and none where the load table holds no row

-- === Part A — the columns ===================================================

BEGIN;

DO $$
DECLARE
    a bigint;
    w bigint;
BEGIN
    INSERT INTO public.osm_extract_load (extract_sha256, way_features, way_rows, barrier_features, barrier_rows,
                                         barrier_way_rows, way_exit_rows, areas_skipped, ways_skipped)
    VALUES (repeat('a', 64), 0, 0, 0, 0, 0, 0, 86, 2);

    SELECT areas_skipped, ways_skipped INTO a, w FROM public.osm_extract_load WHERE extract_sha256 = repeat('a', 64);
    IF a IS DISTINCT FROM 86 OR w IS DISTINCT FROM 2 THEN
        RAISE EXCEPTION 'a load recorded as skipping 86 areas and 2 ways reads back as % and %', a, w;
    END IF;

    -- A row written as the loader before ADR-0009 wrote it, naming neither.
    INSERT INTO public.osm_extract_load (extract_sha256, way_features, way_rows, barrier_features, barrier_rows,
                                         barrier_way_rows, way_exit_rows)
    VALUES (repeat('b', 64), 0, 0, 0, 0, 0, 0);

    SELECT areas_skipped, ways_skipped INTO a, w FROM public.osm_extract_load WHERE extract_sha256 = repeat('b', 64);
    IF a IS DISTINCT FROM 0 OR w IS DISTINCT FROM 0 THEN
        RAISE EXCEPTION 'a load naming no skip counts reads back as % areas and % ways skipped, want 0 and 0', a, w;
    END IF;

    BEGIN
        INSERT INTO public.osm_extract_load (extract_sha256, way_features, way_rows, barrier_features, barrier_rows,
                                             barrier_way_rows, way_exit_rows, areas_skipped)
        VALUES (repeat('c', 64), 0, 0, 0, 0, 0, 0, -1);
        RAISE EXCEPTION 'a load was recorded as skipping -1 areas';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO public.osm_extract_load (extract_sha256, way_features, way_rows, barrier_features, barrier_rows,
                                             barrier_way_rows, way_exit_rows, ways_skipped)
        VALUES (repeat('d', 64), 0, 0, 0, 0, 0, 0, -1);
        RAISE EXCEPTION 'a load was recorded as skipping -1 ways';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO public.osm_extract_load (extract_sha256, way_features, way_rows, barrier_features, barrier_rows,
                                             barrier_way_rows, way_exit_rows, areas_skipped)
        VALUES (repeat('e', 64), 0, 0, 0, 0, 0, 0, NULL);
        RAISE EXCEPTION 'a load was recorded with its skipped areas unknown';
    EXCEPTION WHEN not_null_violation THEN
        NULL;
    END;
END
$$;

ROLLBACK;

-- === Part B — the guard's read ==============================================
--
-- The statement `service/internal/accessload/write.go` runs as
-- `predecessorSkips`: the load the guard compares with, its skipped features,
-- areas and ways together, and whether it is current — the current load, or,
-- where none is, the load most recently made current, by `loaded_at`
-- (FR-145, DECISIONS.md § RD-097). The rows below are inserted so that the
-- latest `loaded_at` is not the highest id, and the current row is neither.

BEGIN;

DO $$
DECLARE
    n integer;
    id_latest bigint;
    id_current bigint;
    got bigint;
    s bigint;
    c boolean;
BEGIN
    IF EXISTS (SELECT 1 FROM public.osm_extract_load) THEN
        RAISE NOTICE 'the load table holds a row on this copy, so part B cannot read the empty case — not a pass';
        RETURN;
    END IF;

    SELECT count(*) INTO n FROM (
        SELECT id, areas_skipped + ways_skipped, current FROM public.osm_extract_load
         ORDER BY current DESC, loaded_at DESC, id DESC LIMIT 1 FOR UPDATE) q;
    IF n <> 0 THEN
        RAISE EXCEPTION 'with the load table empty the guard reads % rows, want none', n;
    END IF;

    -- Three loads, none current: the latest made current is inserted first,
    -- so it has the lowest id.
    INSERT INTO public.osm_extract_load (extract_sha256, way_features, way_rows, barrier_features, barrier_rows,
                                         barrier_way_rows, way_exit_rows, areas_skipped, ways_skipped, current, loaded_at)
    VALUES (repeat('1', 64), 0, 0, 0, 0, 0, 0, 7, 1, false, now() - interval '1 hour')
    RETURNING id INTO id_latest;

    INSERT INTO public.osm_extract_load (extract_sha256, way_features, way_rows, barrier_features, barrier_rows,
                                         barrier_way_rows, way_exit_rows, areas_skipped, ways_skipped, current, loaded_at)
    VALUES (repeat('f', 64), 0, 0, 0, 0, 0, 0, 12, 3, false, now() - interval '3 hours'),
           (repeat('0', 64), 0, 0, 0, 0, 0, 0, 40, 2, false, now() - interval '2 hours');

    SELECT id, areas_skipped + ways_skipped, current INTO got, s, c FROM public.osm_extract_load
     ORDER BY current DESC, loaded_at DESC, id DESC LIMIT 1 FOR UPDATE;
    IF got IS DISTINCT FROM id_latest OR s IS DISTINCT FROM 8 OR c THEN
        RAISE EXCEPTION 'with no load current the guard reads load % skipping % (current=%), want load %, the latest by loaded_at, skipping 8 and not current', got, s, c, id_latest;
    END IF;

    -- The oldest made current again: the current load comes first, whatever
    -- its loaded_at.
    UPDATE public.osm_extract_load SET current = true WHERE extract_sha256 = repeat('f', 64) RETURNING id INTO id_current;

    SELECT id, areas_skipped + ways_skipped, current INTO got, s, c FROM public.osm_extract_load
     ORDER BY current DESC, loaded_at DESC, id DESC LIMIT 1 FOR UPDATE;
    IF got IS DISTINCT FROM id_current OR s IS DISTINCT FROM 15 OR NOT c THEN
        RAISE EXCEPTION 'with load % current the guard reads load % skipping % (current=%), want the current load, skipping 15', id_current, got, s, c;
    END IF;
END
$$;

ROLLBACK;
