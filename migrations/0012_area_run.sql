-- RD-106. Derived evidence only. Rollback with 0012_area_run.down.sql.
-- Existing loads deliberately receive no publication.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

CREATE TABLE IF NOT EXISTS public.area_run_part (
    load_id bigint NOT NULL REFERENCES public.osm_extract_load(id),
    way_id bigint NOT NULL CHECK (way_id > 0),
    seg integer NOT NULL CHECK (seg > 0),
    part integer NOT NULL CHECK (part > 0),
    a bigint NOT NULL CHECK (a > 0),
    b bigint NOT NULL CHECK (b > 0 AND b <> a),
    ax double precision NOT NULL CHECK (ax BETWEEN -180 AND 180),
    ay double precision NOT NULL CHECK (ay BETWEEN -90 AND 90),
    bx double precision NOT NULL CHECK (bx BETWEEN -180 AND 180),
    by double precision NOT NULL CHECK (by BETWEEN -90 AND 90),
    lo double precision NOT NULL CHECK (lo >= 0),
    hi double precision NOT NULL CHECK (hi > lo AND hi <= 1),
    metres double precision NOT NULL CHECK (metres > 0 AND metres < 'Infinity'),
    highway boolean NOT NULL,
    marked boolean NOT NULL,
    areas text[] NOT NULL CHECK (array_position(areas, NULL) IS NULL),
    touch_lo boolean NOT NULL,
    touch_hi boolean NOT NULL,
    PRIMARY KEY (load_id, way_id, seg, part)
);

-- Only lo=0 and hi=1 meet real nodes. Keep the original endpoints even
-- on interior parts so the reader can place a trace against the source.
CREATE INDEX IF NOT EXISTS area_run_part_a ON public.area_run_part (load_id, a);
CREATE INDEX IF NOT EXISTS area_run_part_b ON public.area_run_part (load_id, b);
CREATE INDEX IF NOT EXISTS area_run_source_gist ON public.area_run_part USING gist
    (ST_SetSRID(ST_MakeLine(ST_MakePoint(ax, ay), ST_MakePoint(bx, by)), 4326));
CREATE INDEX IF NOT EXISTS area_run_marked_gist ON public.access_area USING gist
    ((geom::geometry)) WHERE marked;

CREATE TABLE IF NOT EXISTS public.area_run_unknown (
    load_id bigint NOT NULL REFERENCES public.osm_extract_load(id),
    node_id bigint NOT NULL CHECK (node_id > 0),
    PRIMARY KEY (load_id, node_id)
);

CREATE TABLE IF NOT EXISTS public.area_run_publication (
    load_id bigint PRIMARY KEY REFERENCES public.osm_extract_load(id),
    revision text NOT NULL DEFAULT 'RD-106',
    part_rows bigint NOT NULL CHECK (part_rows >= 0),
    unknown_rows bigint NOT NULL CHECK (unknown_rows >= 0)
);

-- The publication certifies the whole graph. Even a count-preserving
-- edit revokes it in the same transaction. The loader inserts the seal
-- only after both graph tables have passed validation.
CREATE OR REPLACE FUNCTION public.invalidate_area_runs()
RETURNS trigger LANGUAGE plpgsql
SET search_path = pg_catalog, public, pg_temp
AS $$
BEGIN
    DELETE FROM public.area_run_publication;
    RETURN NULL;
END;
$$;

-- Do not inherit evidence built before invalidation was installed.
DELETE FROM public.area_run_publication
WHERE (SELECT count(*) FROM pg_trigger
       WHERE tgrelid IN ('public.area_run_part'::regclass, 'public.area_run_unknown'::regclass)
         AND tgname = 'invalidate_area_runs' AND tgenabled IN ('O','A')) <> 2;

CREATE OR REPLACE TRIGGER invalidate_area_runs
AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON public.area_run_part
FOR EACH STATEMENT EXECUTE FUNCTION public.invalidate_area_runs();

CREATE OR REPLACE TRIGGER invalidate_area_runs
AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON public.area_run_unknown
FOR EACH STATEMENT EXECUTE FUNCTION public.invalidate_area_runs();

-- A feature hit alone loses multiplicity. For each straight pair,
-- compare both ends and each individual ring edge with the geography
-- predicate used by access_crossings. A second lobe can intersect the
-- great circle even when the planar clip only sees the first one.
CREATE OR REPLACE FUNCTION public.area_run_consistent(line geometry, area geography)
RETURNS boolean LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog, public, pg_temp
AS $$
    SELECT ST_Intersects(line, area::geometry) = ST_Intersects(line::geography, area)
       AND ST_Intersects(ST_StartPoint(line), area::geometry) =
           ST_Intersects(ST_StartPoint(line)::geography, area)
       AND ST_Intersects(ST_EndPoint(line), area::geometry) =
           ST_Intersects(ST_EndPoint(line)::geography, area)
       AND NOT EXISTS (
           SELECT FROM ST_DumpSegments(area::geometry) e
           WHERE ST_Intersects(line, e.geom) IS DISTINCT FROM
                 ST_Intersects(line::geography, e.geom::geography)
       )
$$;

-- Called once inside the loader's feature replacement transaction. The
-- loader checks COPY counts against the reader. Consume staging on success.
CREATE OR REPLACE FUNCTION public.publish_area_runs(p_load bigint)
RETURNS void LANGUAGE plpgsql
SET search_path = pg_catalog, public, pg_temp
AS $$
BEGIN
    -- Serialize with edits even if invoked outside the loader's TRUNCATE.
    LOCK TABLE public.area_run_part, public.area_run_unknown IN SHARE ROW EXCLUSIVE MODE;
    PERFORM 1 FROM public.osm_extract_load
    WHERE id = p_load AND current
      AND way_rows = (SELECT count(*) FROM public.access_way)
      AND area_rows = (SELECT count(*) FROM public.access_area)
    FOR UPDATE;
    IF NOT FOUND OR EXISTS (SELECT FROM public.area_run_publication)
       OR EXISTS (SELECT FROM public.area_run_part)
       OR EXISTS (SELECT FROM public.area_run_unknown) THEN
        RAISE EXCEPTION 'area run load mismatch or previous evidence still present';
    END IF;

    IF NOT EXISTS (SELECT FROM pg_temp.run_node)
       OR NOT EXISTS (SELECT FROM pg_temp.run_road)
       OR EXISTS (SELECT FROM pg_temp.run_node WHERE id IS NULL OR id <= 0)
       OR EXISTS (SELECT FROM pg_temp.run_road
                  WHERE id IS NULL OR id <= 0 OR nodes IS NULL
                     OR cardinality(nodes) = 0 OR array_ndims(nodes) <> 1
                     OR array_lower(nodes, 1) <> 1) THEN
        RAISE EXCEPTION 'missing or malformed area run input';
    END IF;

    -- LoadFile already supplies primary keys. Also accept bare staging
    -- tables without silently multiplying segments on duplicate IDs.
    IF NOT EXISTS (SELECT FROM pg_index WHERE indrelid = 'pg_temp.run_node'::regclass
                   AND indisprimary AND indnkeyatts = 1 AND indkey[0] = (
                       SELECT attnum FROM pg_attribute WHERE attrelid = indrelid AND attname = 'id')) THEN
        CREATE UNIQUE INDEX IF NOT EXISTS area_run_node_id ON pg_temp.run_node (id);
    END IF;
    IF NOT EXISTS (SELECT FROM pg_index WHERE indrelid = 'pg_temp.run_road'::regclass
                   AND indisprimary AND indnkeyatts = 1 AND indkey[0] = (
                       SELECT attnum FROM pg_attribute WHERE attrelid = indrelid AND attname = 'id')) THEN
        CREATE UNIQUE INDEX IF NOT EXISTS area_run_road_id ON pg_temp.run_road (id);
    END IF;
    ANALYZE pg_temp.run_node;
    ANALYZE pg_temp.run_road;
    ANALYZE public.access_area;
    ANALYZE public.access_way;

    -- Non-highway markings are also part of the lower-bound network.
    -- Where both sources name a way, its ordered nodes and points must agree.
    IF EXISTS (
        SELECT FROM public.access_way w
        LEFT JOIN pg_temp.run_road r ON r.id = w.way_id
        WHERE (w.marked OR r.id IS NOT NULL)
          AND (ST_NPoints(w.geom::geometry) <> cardinality(w.nodes)
               OR (r.id IS NOT NULL AND w.nodes <> r.nodes))
    ) THEN
        RAISE EXCEPTION 'inconsistent access way nodes';
    END IF;

    CREATE TEMP TABLE ar_segment ON COMMIT DROP AS
    WITH roads AS (
        SELECT r.id, r.nodes, true AS highway, coalesce(w.marked, false) AS marked,
               w.geom::geometry AS original
        FROM pg_temp.run_road r LEFT JOIN public.access_way w ON w.way_id = r.id
        UNION ALL
        SELECT w.way_id, w.nodes, false, true, w.geom::geometry
        FROM public.access_way w
        WHERE w.marked AND NOT EXISTS (SELECT FROM pg_temp.run_road r WHERE r.id = w.way_id)
    ), vertices AS (
        SELECT r.id, r.highway, r.marked, i::integer AS i, node AS a, r.nodes[i+1] AS b,
               ST_PointN(r.original, i::integer) AS pa, ST_PointN(r.original, i::integer+1) AS pb
        FROM roads r CROSS JOIN LATERAL unnest(r.nodes) WITH ORDINALITY AS v(node,i)
        WHERE i < cardinality(r.nodes)
    ), points AS (
        SELECT v.*,
               CASE WHEN na.lon BETWEEN -180 AND 180 AND na.lat BETWEEN -90 AND 90
                    THEN ST_SetSRID(ST_MakePoint(na.lon, na.lat), 4326)
                    WHEN NOT highway AND na.id IS NULL THEN pa END AS x,
               CASE WHEN nb.lon BETWEEN -180 AND 180 AND nb.lat BETWEEN -90 AND 90
                    THEN ST_SetSRID(ST_MakePoint(nb.lon, nb.lat), 4326)
                    WHEN NOT highway AND nb.id IS NULL THEN pb END AS y
        FROM vertices v
        LEFT JOIN pg_temp.run_node na ON na.id = v.a
        LEFT JOIN pg_temp.run_node nb ON nb.id = v.b
    )
    SELECT id AS way_id, i AS seg, a, b, highway, marked,
           ST_MakeLine(x,y) AS line,
           (pa IS NOT NULL AND x IS NOT NULL AND NOT ST_Equals(pa,x))
           OR (pb IS NOT NULL AND y IS NOT NULL AND NOT ST_Equals(pb,y)) AS mismatch
    FROM points;

    IF EXISTS (SELECT FROM pg_temp.ar_segment WHERE mismatch) THEN
        RAISE EXCEPTION 'access way differs from staged coordinates';
    END IF;

    -- Lose the entire road if any link is unknown. A truncated prefix
    -- must never witness a clear continuation or hide a shorter branch.
    CREATE TEMP TABLE ar_bad ON COMMIT DROP AS
    SELECT way_id FROM pg_temp.ar_segment
    WHERE a IS NULL OR b IS NULL OR a <= 0 OR b <= 0 OR a = b
       OR line IS NULL OR NOT (ST_Length(line::geography) > 0)
    UNION
    SELECT id FROM pg_temp.run_road WHERE cardinality(nodes) < 2
    UNION
    SELECT s.way_id FROM pg_temp.ar_segment s
    -- Probe both indexes before comparing boundary segments. A single
    -- OR join can run the ring walk for every road/area pair.
    CROSS JOIN LATERAL (
        SELECT geom FROM public.access_area
        WHERE marked AND ST_Intersects(geom::geometry,s.line)
        UNION ALL
        SELECT geom FROM public.access_area
        WHERE marked AND ST_Intersects(geom,s.line::geography)
          AND NOT ST_Intersects(geom::geometry,s.line)
    ) a
    WHERE public.area_run_consistent(s.line,a.geom) IS NOT TRUE;
    ANALYZE pg_temp.ar_bad;

    CREATE TEMP TABLE ar_unknown ON COMMIT DROP AS
    SELECT DISTINCT n AS node_id
    FROM pg_temp.ar_bad d JOIN (
        SELECT id, nodes FROM pg_temp.run_road
        UNION ALL SELECT way_id, nodes FROM public.access_way WHERE marked
    ) r ON r.id = d.way_id CROSS JOIN LATERAL unnest(r.nodes) n
    WHERE n > 0;
    INSERT INTO public.area_run_unknown SELECT p_load, node_id FROM pg_temp.ar_unknown;
    DELETE FROM pg_temp.ar_segment s USING pg_temp.ar_bad d WHERE s.way_id = d.way_id;
    ANALYZE pg_temp.ar_segment;

    -- Planar fractions on the original 4326 line. Keep each connected
    -- component separately, including zero-width contacts. Measuring with
    -- geography happens only after cutting. No buffer or snapping.
    CREATE TEMP TABLE ar_hit ON COMMIT DROP AS
    SELECT s.way_id, s.seg, a.osm_type::text || a.osm_id AS feature,
           least(f,u) AS l, greatest(f,u) AS h,
           ST_Dimension(d.geom) AS dimension
    FROM pg_temp.ar_segment s JOIN public.access_area a
      ON a.marked AND ST_Intersects(a.geom::geometry, s.line)
    LEFT JOIN LATERAL ST_Dump(ST_Intersection(s.line, a.geom::geometry)) d ON true
    CROSS JOIN LATERAL (
        SELECT ST_LineLocatePoint(s.line, CASE WHEN ST_Dimension(d.geom) = 0 THEN d.geom ELSE ST_StartPoint(d.geom) END) AS f,
               ST_LineLocatePoint(s.line, CASE WHEN ST_Dimension(d.geom) = 0 THEN d.geom ELSE ST_EndPoint(d.geom) END) AS u
    ) offsets;

    IF EXISTS (SELECT FROM pg_temp.ar_hit WHERE l IS NULL OR h IS NULL
               OR dimension NOT IN (0,1) OR (dimension = 1 AND l = h)) THEN
        RAISE EXCEPTION 'unrepresentable area contact';
    END IF;
    CREATE INDEX ON pg_temp.ar_hit (way_id, seg);
    ANALYZE pg_temp.ar_hit;

    CREATE TEMP TABLE ar_way ON COMMIT DROP AS
    SELECT way_id FROM pg_temp.ar_hit UNION SELECT way_id FROM pg_temp.ar_segment WHERE marked;
    ANALYZE pg_temp.ar_way;

    CREATE TEMP TABLE ar_node ON COMMIT DROP AS
    SELECT DISTINCT unnest(ARRAY[a,b]) AS id FROM pg_temp.ar_segment JOIN pg_temp.ar_way USING (way_id);
    ANALYZE pg_temp.ar_node;

    -- The trace can continue beyond the first clear segment on the same
    -- way. Expand once from the original node set, never transitively.
    INSERT INTO pg_temp.ar_way
    SELECT DISTINCT s.way_id FROM pg_temp.ar_segment s
    LEFT JOIN pg_temp.ar_node na ON na.id = s.a
    LEFT JOIN pg_temp.ar_node nb ON nb.id = s.b
    WHERE s.highway AND (na.id IS NOT NULL OR nb.id IS NOT NULL)
      AND NOT EXISTS (SELECT FROM pg_temp.ar_way w WHERE w.way_id = s.way_id);
    ANALYZE pg_temp.ar_way;

    CREATE TEMP TABLE ar_keep ON COMMIT DROP AS
    SELECT s.* FROM pg_temp.ar_segment s JOIN pg_temp.ar_way USING (way_id);
    CREATE UNIQUE INDEX ON pg_temp.ar_keep (way_id, seg);
    ANALYZE pg_temp.ar_keep;

    CREATE TEMP TABLE ar_expected ON COMMIT DROP AS
    WITH cuts AS (
        SELECT way_id, seg, unnest(ARRAY[0,1]::double precision[]) AS pos FROM pg_temp.ar_keep
        UNION
        SELECT way_id, seg, unnest(ARRAY[l,h]) FROM pg_temp.ar_hit
    ), spans AS (
        SELECT way_id, seg, row_number() OVER ord AS part,
               pos AS lo, lead(pos) OVER ord AS hi
        FROM cuts WINDOW ord AS (PARTITION BY way_id, seg ORDER BY pos)
    )
    SELECT p_load AS load_id, s.way_id, s.seg, p.part::integer, a, b,
           ST_X(ST_StartPoint(line)) AS ax, ST_Y(ST_StartPoint(line)) AS ay,
           ST_X(ST_EndPoint(line)) AS bx, ST_Y(ST_EndPoint(line)) AS by,
           lo, hi, ST_Length(ST_LineSubstring(line, lo, hi)::geography) AS metres,
           highway, marked, c.areas, c.touch_lo, c.touch_hi
    FROM pg_temp.ar_keep s JOIN spans p USING (way_id, seg)
    CROSS JOIN LATERAL (
        SELECT coalesce(array_agg(DISTINCT feature ORDER BY feature)
                        FILTER (WHERE l <= lo AND hi <= h), '{}'::text[]) AS areas,
               coalesce(bool_or(lo BETWEEN l AND h), false) AS touch_lo,
               coalesce(bool_or(hi BETWEEN l AND h), false) AS touch_hi
        FROM pg_temp.ar_hit t WHERE t.way_id = s.way_id AND t.seg = s.seg
    ) c
    WHERE hi IS NOT NULL;
    ANALYZE pg_temp.ar_expected;

    INSERT INTO public.area_run_part SELECT * FROM pg_temp.ar_expected;

    -- Exits are derived by the reader. Compare every incidence and
    -- contact in both directions before publishing the count.
    IF EXISTS (
        SELECT FROM pg_temp.ar_unknown u FULL JOIN public.area_run_unknown p USING (node_id)
        WHERE u.node_id IS NULL OR p.load_id IS DISTINCT FROM p_load
    ) OR EXISTS (
        SELECT FROM pg_temp.ar_expected e FULL JOIN public.area_run_part p
            USING (load_id, way_id, seg, part)
        WHERE e IS DISTINCT FROM p
    ) OR EXISTS (
        SELECT FROM pg_temp.ar_keep k LEFT JOIN (
            SELECT way_id, seg, lo, hi,
                   lag(hi, 1, 0::double precision) OVER ord AS previous,
                   lead(lo, 1, 1::double precision) OVER ord AS following
            FROM public.area_run_part WHERE load_id = p_load
            WINDOW ord AS (PARTITION BY way_id, seg ORDER BY part)
        ) p USING (way_id, seg)
        WHERE p.lo IS NULL OR p.lo <> previous OR p.hi <> following
    ) THEN
        RAISE EXCEPTION 'incomplete area run graph';
    END IF;

    ANALYZE public.area_run_part;
    ANALYZE public.area_run_unknown;
    TRUNCATE pg_temp.run_node, pg_temp.run_road;
    DROP TABLE pg_temp.ar_expected, pg_temp.ar_keep, pg_temp.ar_node, pg_temp.ar_way,
               pg_temp.ar_hit, pg_temp.ar_unknown, pg_temp.ar_bad, pg_temp.ar_segment;
    INSERT INTO public.area_run_publication (load_id, revision, part_rows, unknown_rows)
    VALUES (p_load, 'RD-106', (SELECT count(*) FROM public.area_run_part),
                              (SELECT count(*) FROM public.area_run_unknown));
    IF NOT FOUND THEN
        RAISE EXCEPTION 'missing area run publication';
    END IF;
END;
$$;

COMMIT;
