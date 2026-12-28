-- #293, RD-106. Disposable PostGIS database only. Every probe rolls back.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

SELECT table_name, column_name, udt_name, is_nullable
FROM information_schema.columns
WHERE table_schema='public' AND table_name IN ('area_run_part','area_run_unknown','area_run_publication')
ORDER BY table_name, ordinal_position;
SELECT conrelid::regclass, pg_get_constraintdef(oid) FROM pg_constraint
WHERE conrelid IN ('public.area_run_part'::regclass, 'public.area_run_unknown'::regclass,
                   'public.area_run_publication'::regclass);
SELECT tgrelid::regclass, pg_get_triggerdef(oid) FROM pg_trigger
WHERE tgrelid IN ('public.area_run_part'::regclass, 'public.area_run_unknown'::regclass,
                  'public.area_run_publication'::regclass);

-- Isolate the fixture on populated disposable copies too. Rollback restores
-- the previous graph, features and load selection together.
TRUNCATE public.access_way_exit, public.access_barrier_way, public.access_area,
         public.access_way, public.area_run_part, public.area_run_unknown,
         public.area_run_publication;
UPDATE public.osm_extract_load SET current=false WHERE current;

-- Two different OSM namespaces share an ID. The permissive area covers the
-- entire road and must contribute neither a restriction nor an exit.
INSERT INTO public.access_area(osm_type,osm_id,access,geom) VALUES
 ('w',43,'private','SRID=4326;MULTIPOLYGON(((-.01 59.999,.02 59.999,.02 60.001,.04 60.001,.04 60.000005,.06 60.000005,.06 60.002,-.01 60.002,-.01 59.999)))'),
 ('w',44,'private','SRID=4326;MULTIPOLYGON(((0 0,.001 .001,-.001 .001,0 0)))'),
 ('w',41,'private',ST_Multi(ST_MakeEnvelope(10.002,59.999,10.006,60.001,4326))),
 ('r',41,'no',     ST_Multi(ST_MakeEnvelope(10.004,59.999,10.008,60.001,4326))),
 ('r',42,'yes',    ST_Multi(ST_MakeEnvelope(9.99,59.99,10.02,60.01,4326)));

INSERT INTO public.access_way(way_id,nodes,access,geom) VALUES
 (102,'{4,5}','private','SRID=4326;LINESTRING(10 60.0005,10.010 60.0005)'),
 (103,'{6,7}','no','SRID=4326;LINESTRING(10 60.005,10.010 60.005)');

INSERT INTO public.osm_extract_load
 (extract_sha256,way_features,way_rows,barrier_features,barrier_rows,barrier_way_rows,
  way_exit_rows,area_features,area_rows,current,classification_revision,service_tags_revision)
VALUES (repeat('a',64),2,2,0,0,0,0,5,5,true,'RD-088',2);

DO $$
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF EXISTS (SELECT FROM public.area_run_publication)
       OR EXISTS (SELECT FROM public.area_run_part) OR EXISTS (SELECT FROM public.area_run_unknown) THEN
        RAISE EXCEPTION 'manual load acquired evidence without staging';
    END IF;
END $$;

CREATE TEMP TABLE run_node(id bigint PRIMARY KEY, lon double precision, lat double precision) ON COMMIT DROP;
CREATE TEMP TABLE run_road(id bigint PRIMARY KEY, nodes bigint[]) ON COMMIT DROP;
DO $$
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    BEGIN
        PERFORM public.publish_area_runs(id) FROM public.osm_extract_load WHERE current;
        RAISE EXCEPTION USING ERRCODE='P0004', MESSAGE='empty staging produced proof';
    EXCEPTION WHEN raise_exception THEN NULL;
    END;
END $$;

INSERT INTO pg_temp.run_node VALUES
 (16,0,60),(17,0.1,60),
 (1,10,60),(2,10.010,60),(3,10.011,60),
 (4,10,60.0005),(5,10.010,60.0005),
 (6,10,60.005),(7,10.010,60.005),(8,10.011,60.005),(15,10.012,60.005),
 (9,10.010,60.005),(10,10.012,60.005),
 -- Follow the western boundary of r41 inside w41 on a meridian.
 (11,10.004,59.998),(12,10.004,60.002),
 -- The equator touches only the southern vertex of w44.
 (13,-.002,0),(14,.002,0);
INSERT INTO pg_temp.run_road VALUES
 (101,'{1,2,3}'), (102,'{4,5}'),
 (104,'{7,8,15}'), (105,'{9,10}'), (106,'{6,999,10}'),
 (107,'{11,12}'), (108,'{13,14}'), (109,'{16,17}');

-- One planar prefix hides an exit, re-entry and second exit on the arc.
DO $$
DECLARE
    edge geometry := 'SRID=4326;LINESTRING(0 60,0.1 60)';
    feature geography := (SELECT geom FROM public.access_area WHERE osm_type='w' AND osm_id=43);
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF ST_Equals(ST_Intersection(edge,feature::geometry),
                 'SRID=4326;LINESTRING(0 60,0.02 60)'::geometry) IS NOT TRUE
       OR (SELECT count(*) FROM ST_DumpSegments(feature::geometry) side
           WHERE ST_Intersects(edge::geography,side.geom::geography)) <> 3 THEN
        RAISE EXCEPTION 'expected one planar prefix and three geographic boundary crossings on 109';
    END IF;
    IF public.area_run_consistent(edge,feature) IS NOT FALSE THEN
        RAISE EXCEPTION 'geographic re-entry on 109 accepted as a single exit';
    END IF;
END $$;

-- Omit one clear continuation during insertion to test publication validation.
CREATE FUNCTION pg_temp.omit_row() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RETURN NULL;
END $$;

DO $$
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    BEGIN
        UPDATE pg_temp.run_node SET lon=10.001 WHERE id=4;
        PERFORM public.publish_area_runs(id) FROM public.osm_extract_load WHERE current;
        RAISE EXCEPTION USING ERRCODE='P0004', MESSAGE='conflicting marked road accepted';
    EXCEPTION WHEN raise_exception THEN NULL;
    END;
    BEGIN
        CREATE TRIGGER omit_unknown BEFORE INSERT ON public.area_run_unknown
        FOR EACH ROW WHEN (NEW.node_id=6) EXECUTE FUNCTION pg_temp.omit_row();
        PERFORM public.publish_area_runs(id) FROM public.osm_extract_load WHERE current;
        RAISE EXCEPTION USING ERRCODE='P0004', MESSAGE='missing unknown incidence accepted';
    EXCEPTION WHEN raise_exception THEN NULL;
    END;
    BEGIN
        CREATE TRIGGER omit_exit BEFORE INSERT ON public.area_run_part
        FOR EACH ROW WHEN (NEW.way_id=101 AND NEW.seg=1 AND NEW.part=5)
        EXECUTE FUNCTION pg_temp.omit_row();
        PERFORM public.publish_area_runs(id) FROM public.osm_extract_load WHERE current;
        RAISE EXCEPTION USING ERRCODE='P0004', MESSAGE='missing exit accepted';
    EXCEPTION WHEN raise_exception THEN NULL;
    END;
END $$;

SELECT public.publish_area_runs(id) FROM public.osm_extract_load WHERE current;

DO $$
DECLARE
    load bigint := (SELECT id FROM public.osm_extract_load WHERE current);
    nearest double precision;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF NOT EXISTS (SELECT FROM public.area_run_publication
                   WHERE load_id=load AND revision='RD-106'
                     AND part_rows=(SELECT count(*) FROM public.area_run_part WHERE load_id=load)
                     AND unknown_rows=(SELECT count(*) FROM public.area_run_unknown WHERE load_id=load)) THEN
        RAISE EXCEPTION 'publication revision or counts differ from graph';
    END IF;

    -- Compare in both directions, including clear approach and continuation.
    IF EXISTS (
        WITH expected(part,areas) AS (VALUES
            (1,'{}'::text[]),(2,'{w41}'),(3,'{w41,r41}'),(4,'{r41}'),(5,'{}')),
        actual AS (SELECT * FROM public.area_run_part WHERE load_id=load AND way_id=101 AND seg=1)
        SELECT FROM expected e FULL JOIN actual p USING (part)
        WHERE e.part IS NULL OR p.part IS NULL
           OR NOT (p.areas @> e.areas AND cardinality(p.areas)=cardinality(e.areas))
           OR (a,b,ax,ay,bx,by,highway,marked) IS DISTINCT FROM
              (1::bigint,2::bigint,10::float8,60::float8,10.010::float8,60::float8,true,false)
           OR abs(lo-(e.part-1)*0.2)>1e-9 OR abs(hi-e.part*0.2)>1e-9
           OR abs(metres-111.6)>0.1
           OR touch_lo IS DISTINCT FROM (e.part>1) OR touch_hi IS DISTINCT FROM (e.part<5)
    ) THEN
        RAISE EXCEPTION 'wrong source, cuts, contacts, contributors or geography length on 101';
    END IF;

    -- Enter at fraction .55. Only the two clear intervals adjoining the
    -- union witness exits. East is nearer (0.0025 degrees at 60 N).
    SELECT min(abs(boundary-0.55)*metres/(hi-lo)) INTO nearest
    FROM public.area_run_part
    CROSS JOIN LATERAL (VALUES (lo),(hi)) ends(boundary)
    WHERE load_id=load AND way_id=101 AND seg=1 AND highway AND NOT marked
      AND cardinality(areas)=0 AND boundary BETWEEN 0.1 AND 0.9;
    IF nearest IS NULL OR abs(nearest-139.5)>0.1 THEN
        RAISE EXCEPTION 'unexpected nearest clear continuation % m',nearest;
    END IF;
    IF NOT EXISTS (SELECT FROM public.area_run_part WHERE load_id=load AND way_id=101
                   AND seg=2 AND part=1 AND a=2 AND b=3 AND lo=0 AND hi=1 AND areas='{}' AND NOT marked)
       OR (SELECT count(*) FROM public.area_run_part WHERE load_id=load AND way_id=102
           AND highway AND marked AND cardinality(areas)=0) <> 2
       OR NOT EXISTS (SELECT FROM public.area_run_part WHERE load_id=load AND way_id=103
                      AND marked AND NOT highway AND b=7)
       OR NOT EXISTS (SELECT FROM public.area_run_part WHERE load_id=load AND way_id=104
                      AND highway AND NOT marked AND areas='{}' AND a=7 AND b=8 AND seg=1 AND part=1 AND lo=0 AND hi=1)
       OR EXISTS (SELECT FROM public.area_run_part WHERE load_id=load AND way_id IN (105,106)) THEN
        RAISE EXCEPTION 'incorrect way retention, independent marking or real-node exit';
    END IF;
    -- Only B (7) meets marked way 103. The clear way B-C-D must retain
    -- its second segment C-D even though neither end joins a marked way.
    IF NOT EXISTS (SELECT FROM public.area_run_part WHERE load_id=load AND way_id=104
                   AND seg=2 AND part=1 AND a=8 AND b=15 AND lo=0 AND hi=1
                   AND highway AND NOT marked AND areas='{}' AND NOT touch_lo AND NOT touch_hi) THEN
        RAISE EXCEPTION 'adjacent clear way 104 lost C-D or classified it incorrectly';
    END IF;
    IF (SELECT count(*) FROM public.area_run_unknown WHERE load_id=load AND node_id IN (6,10)) <> 2 THEN
        RAISE EXCEPTION 'missing node 999 must poison both known incidences';
    END IF;
    IF EXISTS (SELECT FROM public.area_run_part WHERE load_id=load AND way_id=109)
       OR (SELECT count(*) FROM public.area_run_unknown WHERE load_id=load AND node_id IN (16,17)) <> 2 THEN
        RAISE EXCEPTION 'geographic re-entry must discard way 109 and mark both endpoints unknown';
    END IF;
    IF NOT EXISTS (SELECT FROM public.area_run_part WHERE load_id=load AND way_id=107
                   AND areas @> ARRAY['w41','r41'] AND lo<0.5 AND hi>0.5)
       OR (SELECT count(*) FROM public.area_run_part WHERE load_id=load AND way_id=108
           AND areas='{}' AND NOT marked AND (touch_lo OR touch_hi)) <> 2 THEN
        RAISE EXCEPTION 'boundary coverage or isolated point contact lost';
    END IF;
END $$;
DO $$
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    BEGIN
        UPDATE public.area_run_part SET metres='NaN' WHERE way_id=101;
        RAISE EXCEPTION 'NaN length accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.area_run_part SET hi=lo WHERE way_id=101;
        RAISE EXCEPTION 'empty portion accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END $$;

-- Each subtransaction starts with the same published graph. A zero-row
-- UPDATE distinguishes statement triggers from row triggers.
DO $$
DECLARE
    mutation text;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    FOREACH mutation IN ARRAY ARRAY[
        'UPDATE public.area_run_part SET metres=metres+1 WHERE way_id=104',
        'UPDATE public.area_run_unknown SET node_id=900 WHERE node_id=6',
        'UPDATE public.area_run_part SET marked=false WHERE false',
        'UPDATE public.area_run_unknown SET node_id=1 WHERE false',
        'DELETE FROM public.area_run_part WHERE way_id=104',
        'DELETE FROM public.area_run_unknown WHERE node_id=6',
        'INSERT INTO public.area_run_part
            (load_id,way_id,seg,part,a,b,ax,ay,bx,by,lo,hi,metres,highway,marked,areas,touch_lo,touch_hi)
         SELECT load_id,900,seg,part,a,b,ax,ay,bx,by,lo,hi,metres,highway,marked,areas,touch_lo,touch_hi
         FROM public.area_run_part WHERE way_id=104',
        'INSERT INTO public.area_run_unknown SELECT id,900 FROM public.osm_extract_load WHERE current',
        'TRUNCATE public.area_run_part',
        'TRUNCATE public.area_run_unknown'
    ] LOOP
        IF NOT EXISTS (SELECT FROM public.area_run_publication WHERE revision='RD-106') THEN
            RAISE EXCEPTION 'missing proof before %', mutation;
        END IF;
        BEGIN
            EXECUTE mutation;
            IF EXISTS (SELECT FROM public.area_run_publication WHERE revision='RD-106') THEN
                RAISE EXCEPTION 'proof survived %', mutation;
            END IF;
            RAISE SQLSTATE 'Z0293'; -- restore both evidence and proof
        EXCEPTION WHEN SQLSTATE 'Z0293' THEN NULL;
        END;
    END LOOP;
END $$;

-- Enough distinct roads and areas for selective lookups with normal planner settings.
INSERT INTO public.area_run_part
 (load_id,way_id,seg,part,a,b,ax,ay,bx,by,lo,hi,metres,highway,marked,areas,touch_lo,touch_hi)
SELECT id,1000+i,1,1,10000+i,20000+i,x,61,x+0.001,61,0,1,54.1,true,true,'{}',false,false
FROM public.osm_extract_load CROSS JOIN generate_series(1,4096) i
CROSS JOIN LATERAL (SELECT 11+i*0.002 AS x) pos WHERE current;
INSERT INTO public.access_area(osm_type,osm_id,access,geom)
SELECT 'r',1000+i,'private',ST_Multi(ST_MakeEnvelope(11+i*0.002,61,11.001+i*0.002,61.001,4326))
FROM generate_series(1,4096) i;
ANALYZE public.area_run_part;
ANALYZE public.access_area;

CREATE TEMP TABLE plans (idx text, "QUERY PLAN" json) ON COMMIT DROP;
DO $$
DECLARE
    probe record;
    plan json;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    FOR probe IN SELECT * FROM (VALUES
        ('area_run_part_a', 'SELECT way_id FROM public.area_run_part
            WHERE load_id=(SELECT id FROM public.osm_extract_load WHERE current) AND a=10001 AND lo=0'),
        ('area_run_part_b', 'SELECT way_id FROM public.area_run_part
            WHERE load_id=(SELECT id FROM public.osm_extract_load WHERE current) AND b=20001 AND hi=1'),
        ('area_run_source_gist', 'SELECT way_id FROM public.area_run_part
            WHERE ST_SetSRID(ST_MakeLine(ST_MakePoint(ax,ay),ST_MakePoint(bx,by)),4326)
                  && ST_MakeEnvelope(11.0022,60.999,11.0028,61.001,4326)'),
        ('area_run_marked_gist', 'SELECT osm_id FROM public.access_area WHERE marked AND
            ST_Intersects(geom::geometry,ST_SetSRID(ST_MakePoint(11.0025,61.0005),4326))')
    ) AS probes(idx,sql_text) LOOP
        EXECUTE 'EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) ' || probe.sql_text INTO plan;
        IF position(probe.idx IN plan::text)=0 OR (plan->0->'Plan'->>'Actual Rows')::numeric <> 1 THEN
            RAISE EXCEPTION 'expected one row via %, got %', probe.idx, plan;
        END IF;
        INSERT INTO pg_temp.plans VALUES (probe.idx,plan);
    END LOOP;
END $$;
SELECT * FROM pg_temp.plans;

ROLLBACK;
