-- #427. Derived elevation data, independent of the OSM publication.
-- Requires the PostGIS raster package. Install deliberately, never at boot.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;
CREATE EXTENSION IF NOT EXISTS postgis_raster SCHEMA public;

-- ST_BandMetaData returns a set, which cannot appear in a CHECK directly.
CREATE OR REPLACE FUNCTION public.elevation_in_database(public.raster)
RETURNS boolean LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog, public, pg_temp
AS $$
    SELECT count(*) = 1 AND bool_and(isoutdb IS FALSE)
      FROM public.ST_BandMetaData($1, 1)
$$;

CREATE TABLE IF NOT EXISTS public.elevation_block (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    manifest_sha256 text NOT NULL CHECK (manifest_sha256 ~ '^[0-9a-f]{64}$'),
    rast public.raster NOT NULL,
    CHECK (ST_SRID(rast) = 4326 AND ST_NumBands(rast) = 1
        AND ST_BandPixelType(rast, 1) = '32BF'
        AND public.elevation_in_database(rast)
        AND ST_Width(rast) BETWEEN 1 AND 128 AND ST_Height(rast) BETWEEN 1 AND 128
        AND ST_SkewX(rast) = 0 AND ST_SkewY(rast) = 0
        AND ST_ScaleX(rast) > 0 AND ST_ScaleX(rast) < 'Infinity'::float8
        AND ST_ScaleY(rast) < 0 AND ST_ScaleY(rast) > '-Infinity'::float8
        AND abs(ST_UpperLeftX(rast)) < 'Infinity'::float8
        AND abs(ST_UpperLeftY(rast)) < 'Infinity'::float8)
);
CREATE INDEX IF NOT EXISTS elevation_block_extent ON public.elevation_block
    USING gist (ST_ConvexHull(rast));
COMMIT;
