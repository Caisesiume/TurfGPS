-- Disposable PostGIS database only. All synthetic evidence rolls back.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='public.access_area'::regclass;
SELECT pg_get_triggerdef(oid) FROM pg_trigger WHERE tgrelid='public.access_area'::regclass;

\if :{?notice_upgrade}
DO $$
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF NOT EXISTS (SELECT FROM public.access_area a JOIN pg_temp.legacy_area l USING (osm_type,osm_id)
                   WHERE a.parking_restricted IS NULL AND a.parking_outline IS NULL
                     AND a.marked AND a.access=l.access AND ST_AsBinary(a.geom)=ST_AsBinary(l.geom)) THEN
        RAISE EXCEPTION '0015 changed legacy access evidence';
    END IF;
END $$;
\endif

DO $$
DECLARE
    footprint geography := 'SRID=4326;MULTIPOLYGON(((10 60,10.04 60,10.04 60.04,10 60.04,10 60)))';
    outline geography := 'SRID=4326;MULTIPOLYGON(((10 60,10.04 60,10.04 60.04,10 60.04,10 60),
        (10.01 60.01,10.01 60.03,10.03 60.03,10.03 60.01,10.01 60.01)))';
    hole geography := 'SRID=4326;POINT(10.02 60.02)';
    bad record;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    INSERT INTO public.access_area(osm_type,osm_id,access,geom,parking_restricted,parking_outline)
    VALUES ('r',1,'customers',footprint,true,outline),
           ('r',2,'customers',footprint,true,NULL),
           ('r',3,'private',footprint,false,NULL),
           ('r',4,'private',footprint,NULL,NULL);
    IF NOT EXISTS (SELECT FROM public.access_area WHERE osm_type='r' AND osm_id=1 AND marked
                   AND ST_Covers(geom,hole) AND NOT ST_Covers(parking_outline,hole)
                   AND ST_Covers(parking_outline,'SRID=4326;POINT(10.005 60.02)'::geography)
                   AND ST_Covers(parking_outline,'SRID=4326;POINT(10 60.02)'::geography)
                   AND NOT ST_Covers(parking_outline,'SRID=4326;POINT(9.99 60.02)'::geography)) THEN
        RAISE EXCEPTION 'incorrect parking interior, edge, hole or exterior';
    END IF;
    FOR bad IN SELECT * FROM (VALUES
        ('customers',NULL,outline), ('customers',false,outline), ('yes',true,NULL),
        ('customers',true,'SRID=4326;MULTIPOLYGON EMPTY'::geography),
        ('customers',true,'SRID=4326;MULTIPOLYGON(((10 60,11 61,10 61,11 60,10 60)))'::geography)
    ) AS cases(tag,restricted,shape) LOOP
        BEGIN
            UPDATE public.access_area SET access=bad.tag, parking_restricted=bad.restricted,
                parking_outline=bad.shape WHERE osm_type='r' AND osm_id=1;
            RAISE EXCEPTION 'accepted inconsistent parking evidence %', bad;
        EXCEPTION WHEN check_violation THEN NULL;
        END;
    END LOOP;
END $$;

-- Selective probe with normal planner settings.
INSERT INTO public.access_area(osm_type,osm_id,access,geom,parking_restricted,parking_outline)
SELECT 'w',1000+i,'customers',shape,true,shape
FROM (SELECT i, ST_Multi(ST_MakeEnvelope(11+i*0.002,61,11.001+i*0.002,61.001,4326)) AS shape
      FROM generate_series(1,4096) i) AS areas;
ANALYZE public.access_area;
CREATE TEMP TABLE parking_plan ("QUERY PLAN" json) ON COMMIT DROP;
DO $$
DECLARE
    plan json;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    EXECUTE $query$EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)
        SELECT osm_id FROM public.access_area WHERE parking_restricted IS TRUE
          AND ST_Covers(parking_outline,'SRID=4326;POINT(11.0025 61.0005)'::geography)
    $query$ INTO plan;
    INSERT INTO pg_temp.parking_plan VALUES (plan);
    IF position('access_area_parking_outline_gist' IN plan::text)=0
       OR (plan->0->'Plan'->>'Actual Rows')::numeric IS DISTINCT FROM 1 THEN
        RAISE EXCEPTION 'expected one covered area via parking outline GiST, got %', plan;
    END IF;
END $$;
SELECT * FROM pg_temp.parking_plan;
ROLLBACK;
