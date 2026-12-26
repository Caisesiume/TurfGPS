-- #427. Derived elevation data, independent of the OSM publication.
-- Requires the PostGIS raster package. Install deliberately, never at boot.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;
CREATE EXTENSION IF NOT EXISTS postgis_raster SCHEMA public;

CREATE TABLE IF NOT EXISTS public.elevation_block (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    manifest_sha256 text NOT NULL CHECK (manifest_sha256 ~ '^[0-9a-f]{64}$'),
    rast public.raster NOT NULL,
    CHECK (ST_SRID(rast) = 4326 AND ST_NumBands(rast) = 1
        AND ST_BandPixelType(rast, 1) = '32BF'
        AND (ST_BandMetaData(rast, 1)).isoutdb IS FALSE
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
