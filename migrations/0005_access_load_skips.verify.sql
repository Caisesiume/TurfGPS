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
-- Part B  the guard's read: the current load's skipped features, areas and ways together, and none where no load is current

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
-- The statement `service/internal/accessload/write.go` runs as `currentSkips`:
-- the current load and its skipped features, areas and ways together.

BEGIN;

DO $$
DECLARE
    n integer;
    id_current bigint;
    s bigint;
BEGIN
    IF EXISTS (SELECT 1 FROM public.osm_extract_load WHERE current) THEN
        RAISE NOTICE 'a load is current on this copy, so part B cannot read the no-current case — not a pass';
        RETURN;
    END IF;

    SELECT count(*) INTO n FROM (SELECT id, areas_skipped + ways_skipped FROM public.osm_extract_load WHERE current FOR UPDATE) q;
    IF n <> 0 THEN
        RAISE EXCEPTION 'with no load current the guard reads % rows, want none', n;
    END IF;

    INSERT INTO public.osm_extract_load (extract_sha256, way_features, way_rows, barrier_features, barrier_rows,
                                         barrier_way_rows, way_exit_rows, areas_skipped, ways_skipped, current)
    VALUES (repeat('f', 64), 0, 0, 0, 0, 0, 0, 12, 3, false),
           (repeat('0', 64), 0, 0, 0, 0, 0, 0, 7, 1, true);

    SELECT id INTO id_current FROM public.osm_extract_load WHERE current;

    SELECT count(*) INTO n FROM (SELECT id, areas_skipped + ways_skipped FROM public.osm_extract_load WHERE current FOR UPDATE) q;
    SELECT areas_skipped + ways_skipped INTO s FROM public.osm_extract_load WHERE current FOR UPDATE;
    IF n <> 1 OR s IS DISTINCT FROM 8 THEN
        RAISE EXCEPTION 'the guard reads % rows and % features skipped for current load %, want one row and 8, the current load''s areas and ways together', n, s, id_current;
    END IF;
END
$$;

ROLLBACK;
