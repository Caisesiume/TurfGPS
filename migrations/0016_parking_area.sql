-- #300, FR-129. Independent outlines only. Never infer access, turns or
-- reachability from these rows. Only the full-file loader seals a load.
-- 0016_parking_area.down.sql discards this derived evidence.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

CREATE TABLE IF NOT EXISTS public.parking_area (
    load_id bigint NOT NULL REFERENCES public.osm_extract_load(id),
    osm_type char(1) NOT NULL CHECK (osm_type IN ('w','r')),
    osm_id bigint NOT NULL CHECK (osm_id > 0),
    geom geometry(MultiPolygon,4326) NOT NULL,
    PRIMARY KEY (load_id, osm_type, osm_id),
    CHECK (NOT ST_IsEmpty(geom) AND ST_IsValid(geom)
           AND ST_XMin(geom) >= -180 AND ST_XMax(geom) <= 180
           AND ST_YMin(geom) >= -90 AND ST_YMax(geom) <= 90)
);
CREATE INDEX IF NOT EXISTS parking_area_geom_gist ON public.parking_area USING gist (geom);

CREATE TABLE IF NOT EXISTS public.parking_publication (
    load_id bigint PRIMARY KEY REFERENCES public.osm_extract_load(id),
    area_rows bigint NOT NULL CHECK (area_rows >= 0)
);

LOCK TABLE public.parking_area, public.parking_publication IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    violations bigint;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF EXISTS (
        SELECT FROM (VALUES
            ('parking_area','load_id','bigint'),
            ('parking_area','osm_type','character(1)'),
            ('parking_area','osm_id','bigint'),
            ('parking_area','geom','geometry(MultiPolygon,4326)'),
            ('parking_publication','load_id','bigint'),
            ('parking_publication','area_rows','bigint')
        ) AS expected(tbl,col,typ)
        WHERE NOT EXISTS (
            SELECT FROM pg_attribute
            WHERE attrelid=('public.' || tbl)::regclass AND attname=col
              AND attnotnull AND NOT attisdropped AND attgenerated=''
              AND format_type(atttypid,atttypmod)=typ
        )
    ) THEN
        RAISE EXCEPTION 'incompatible parking evidence columns';
    END IF;

    SELECT count(*) INTO violations FROM public.parking_area a
    LEFT JOIN public.osm_extract_load l ON l.id=a.load_id
    WHERE l.id IS NULL OR osm_type NOT IN ('w','r') OR osm_id <= 0
       OR ST_IsEmpty(geom) OR NOT ST_IsValid(geom)
       OR ST_XMin(geom) < -180 OR ST_XMax(geom) > 180
       OR ST_YMin(geom) < -90 OR ST_YMax(geom) > 90;
    RAISE NOTICE 'parking_area violations: %', violations;
    IF violations <> 0 THEN RAISE EXCEPTION 'invalid parking outlines'; END IF;

    SELECT count(*) INTO violations FROM public.parking_publication p
    LEFT JOIN public.osm_extract_load l ON l.id=p.load_id
    WHERE l.id IS NULL OR p.area_rows <> (
        SELECT count(*) FROM public.parking_area a WHERE a.load_id=p.load_id
    );
    RAISE NOTICE 'parking_publication violations: %', violations;
    IF violations <> 0 THEN RAISE EXCEPTION 'invalid parking publication'; END IF;
END $$;

-- CREATE OR REPLACE preserves the function OID. Check the installed body
-- before replacing it, using the same source for comparison and creation.
DO $$
DECLARE
    expected_body CONSTANT text := $body$
BEGIN
    DELETE FROM public.parking_publication;
    RETURN NULL;
END;
$body$;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    DELETE FROM public.parking_publication
    WHERE NOT EXISTS (
        SELECT FROM pg_trigger t JOIN pg_proc p ON p.oid=t.tgfoid
        JOIN pg_language l ON l.oid=p.prolang
        WHERE t.tgrelid='public.parking_area'::regclass
          AND t.tgname='invalidate_parking_publication' AND t.tgenabled IN ('O','A')
          AND t.tgfoid=to_regprocedure('public.invalidate_parking_publication()')
          AND l.lanname='plpgsql' AND p.prosrc=expected_body
          AND t.tgtype=60 -- AFTER STATEMENT, INSERT | DELETE | UPDATE | TRUNCATE
          AND t.tgqual IS NULL AND cardinality(t.tgattr)=0
    );
    EXECUTE format('CREATE OR REPLACE FUNCTION public.invalidate_parking_publication()
        RETURNS trigger LANGUAGE plpgsql
        SET search_path = pg_catalog, public, pg_temp AS %L', expected_body);
END $$;

CREATE OR REPLACE TRIGGER invalidate_parking_publication
AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON public.parking_area
FOR EACH STATEMENT EXECUTE FUNCTION public.invalidate_parking_publication();

-- Check cardinality once when publishing, never on a route lookup.
-- Serialize the count with writers, which revoke every existing seal.
CREATE OR REPLACE FUNCTION public.check_parking_publication()
RETURNS trigger LANGUAGE plpgsql
SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    LOCK TABLE public.parking_area IN SHARE MODE;
    IF NEW.area_rows IS DISTINCT FROM (
        SELECT count(*) FROM public.parking_area WHERE load_id=NEW.load_id
    ) THEN
        RAISE EXCEPTION 'parking publication count mismatch' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END;
$$;
CREATE OR REPLACE TRIGGER check_parking_publication
BEFORE INSERT OR UPDATE ON public.parking_publication
FOR EACH ROW EXECUTE FUNCTION public.check_parking_publication();
COMMIT;
