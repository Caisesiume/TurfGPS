-- Disposable PostGIS database only. Restore all evidence after the probes.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

SELECT table_name, column_name, udt_name, is_nullable FROM information_schema.columns
WHERE table_schema='public' AND table_name IN ('parking_area','parking_publication')
ORDER BY table_name, ordinal_position;
SELECT conrelid::regclass, pg_get_constraintdef(oid) FROM pg_constraint
WHERE conrelid IN ('public.parking_area'::regclass,'public.parking_publication'::regclass);
SELECT pg_get_triggerdef(oid) FROM pg_trigger
WHERE tgrelid IN ('public.parking_area'::regclass,'public.parking_publication'::regclass);

TRUNCATE public.parking_area, public.parking_publication;
CREATE TEMP TABLE parking_fixture ON COMMIT DROP AS
WITH fixture AS (
    INSERT INTO public.osm_extract_load
        (extract_sha256,way_features,way_rows,barrier_features,barrier_rows,
         barrier_way_rows,way_exit_rows,classification_revision,site_member_rows)
    VALUES (repeat('d',64),0,0,0,0,0,0,'RD-088',0) RETURNING id
)
SELECT id FROM fixture;

DO $$
DECLARE
    lid bigint;
    outline geometry := 'SRID=4326;MULTIPOLYGON(((10 60,10.04 60,10.04 60.04,10 60.04,10 60),
        (10.01 60.01,10.01 60.03,10.03 60.03,10.03 60.01,10.01 60.01)))';
    bad record;
    mutation text;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    SELECT id INTO STRICT lid FROM pg_temp.parking_fixture;
    INSERT INTO public.area_run_publication(load_id,part_rows,unknown_rows) VALUES (lid,0,0);
    INSERT INTO public.parking_area VALUES (lid,'w',1,outline),(lid,'r',1,outline);
    IF NOT EXISTS (SELECT FROM public.parking_area WHERE load_id=lid AND osm_type='r'
        AND ST_Covers(geom,'SRID=4326;POINT(10.005 60.02)'::geometry)
        AND ST_Covers(geom,'SRID=4326;POINT(10 60.02)'::geometry)
        AND NOT ST_Covers(geom,'SRID=4326;POINT(10.02 60.02)'::geometry)
        AND NOT ST_Covers(geom,'SRID=4326;POINT(9.99 60.02)'::geometry)) THEN
        RAISE EXCEPTION 'incorrect interior, edge, hole or exterior';
    END IF;
    BEGIN
        INSERT INTO public.parking_area VALUES (lid,'w',1,outline);
        RAISE EXCEPTION 'duplicate typed identity accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    FOR bad IN SELECT * FROM (VALUES
        ('n',2,outline), ('w',0,outline), ('r',2,NULL),
        ('r',2,'SRID=4326;MULTIPOLYGON EMPTY'::geometry),
        ('r',2,'SRID=4326;MULTIPOLYGON(((10 60,11 61,10 61,11 60,10 60)))'::geometry),
        ('r',2,ST_Translate(outline,0,40)),
        ('r',2,ST_SetSRID(outline,3857)), ('r',2,'SRID=4326;LINESTRING(10 60,11 61)'::geometry)
    ) AS cases(kind,id,shape) LOOP
        BEGIN
            INSERT INTO public.parking_area VALUES (lid,bad.kind,bad.id,bad.shape);
            RAISE EXCEPTION 'invalid parking outline accepted: %', bad;
        EXCEPTION WHEN check_violation OR not_null_violation OR invalid_parameter_value THEN NULL;
        END;
    END LOOP;
    -- PostGIS promotes an individual polygon to this column's MultiPolygon.
    -- Verify the stored type and all rings, including the hole.
    INSERT INTO public.parking_area VALUES (lid,'r',2,ST_GeometryN(outline,1));
    IF NOT EXISTS (SELECT FROM public.parking_area WHERE load_id=lid AND osm_type='r'
        AND osm_id=2 AND ST_AsEWKB(geom)=ST_AsEWKB(outline)) THEN
        RAISE EXCEPTION 'polygon promotion changed the outline';
    END IF;
    DELETE FROM public.parking_area WHERE load_id=lid AND osm_type='r' AND osm_id=2;
    BEGIN
        INSERT INTO public.parking_publication VALUES (lid,-1);
        RAISE EXCEPTION 'negative parking count accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.parking_publication VALUES (lid,0);
        RAISE EXCEPTION 'false empty publication accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    FOREACH mutation IN ARRAY ARRAY['insert','update','delete','truncate'] LOOP
        INSERT INTO public.parking_publication
            SELECT lid,count(*) FROM public.parking_area WHERE load_id=lid;
        BEGIN
            UPDATE public.parking_publication SET area_rows=area_rows+1 WHERE load_id=lid;
            RAISE EXCEPTION 'wrong updated parking count accepted';
        EXCEPTION WHEN check_violation THEN NULL;
        END;
        CASE mutation
            WHEN 'insert' THEN INSERT INTO public.parking_area VALUES (lid,'w',2,outline);
            WHEN 'update' THEN UPDATE public.parking_area SET geom=ST_Translate(geom,0.001,0);
            WHEN 'delete' THEN DELETE FROM public.parking_area WHERE osm_type='r';
            WHEN 'truncate' THEN TRUNCATE public.parking_area;
        END CASE;
        IF EXISTS (SELECT FROM public.parking_publication)
           OR NOT EXISTS (SELECT FROM public.area_run_publication WHERE load_id=lid) THEN
            RAISE EXCEPTION 'incorrect seal invalidation after %', mutation;
        END IF;
    END LOOP;
END $$;

INSERT INTO public.parking_area
SELECT id,'w',i,ST_Multi(ST_MakeEnvelope(11+i*0.002,61,11.001+i*0.002,61.001,4326))
FROM pg_temp.parking_fixture CROSS JOIN generate_series(1,4096) i;
ANALYZE public.parking_area;
ANALYZE pg_temp.parking_fixture;
CREATE TEMP TABLE parking_area_plan ("QUERY PLAN" json) ON COMMIT DROP;
DO $$
DECLARE
    plan json;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    EXECUTE $query$EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)
        SELECT f.osm_type::text,f.osm_id
        FROM pg_temp.parking_fixture v
        LEFT JOIN public.parking_area f ON f.load_id=v.id AND
            ST_Contains(f.geom,ST_SetSRID(ST_MakePoint(11.0025,61.0005),4326))
    $query$ INTO plan;
    -- A left join returns one row even on a miss. Require a real index hit.
    IF NOT jsonb_path_exists(plan::jsonb,
        '$.** ? (@."Index Name" == "parking_area_geom_gist" && @."Actual Rows" == 1)')
       OR (plan->0->'Plan'->>'Actual Rows')::numeric IS DISTINCT FROM 1 THEN
        RAISE EXCEPTION 'expected one parking area via GiST, got %', plan;
    END IF;
    INSERT INTO pg_temp.parking_area_plan VALUES (plan);
END $$;
SELECT * FROM pg_temp.parking_area_plan;
ROLLBACK;
