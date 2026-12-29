-- #278, FR-141 / RD-108. Only the publisher knows whether the feature
-- itself is amenity=parking with its own restriction. Never backfill from
-- site membership, marked or geom (the access footprint fills holes).
-- Rollback via 0015_parking_notice.down.sql discards this evidence.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

ALTER TABLE public.access_area
    ADD COLUMN IF NOT EXISTS parking_restricted boolean,
    ADD COLUMN IF NOT EXISTS parking_outline geography(MultiPolygon,4326);

DO $$
DECLARE
    violations bigint;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF (SELECT count(*) FROM pg_attribute
        WHERE attrelid='public.access_area'::regclass
          AND NOT attisdropped AND NOT attnotnull AND NOT atthasdef AND attgenerated=''
          AND ((attname='parking_restricted' AND atttypid='boolean'::regtype)
            OR (attname='parking_outline' AND format_type(atttypid,atttypmod)='geography(MultiPolygon,4326)'))
       ) <> 2 THEN
        RAISE EXCEPTION 'incompatible access_area parking columns';
    END IF;

    -- NULL flag means legacy. Even a known restriction may lack a
    -- supported outline. Neither missing value establishes coverage.
    SELECT count(*) INTO violations FROM public.access_area
    WHERE (parking_restricted IS TRUE AND NOT marked)
       OR (parking_outline IS NOT NULL AND
           (parking_restricted IS NOT TRUE OR ST_IsEmpty(parking_outline::geometry)
            OR NOT ST_IsValid(parking_outline::geometry)));
    RAISE NOTICE 'access_area parking evidence violations: %', violations;
    IF violations <> 0 THEN RAISE EXCEPTION 'invalid existing parking evidence'; END IF;

    IF NOT EXISTS (SELECT FROM pg_constraint WHERE conrelid='public.access_area'::regclass
                   AND conname='access_area_parking_notice_check') THEN
        ALTER TABLE public.access_area ADD CONSTRAINT access_area_parking_notice_check CHECK (
            (parking_restricted IS NOT TRUE OR marked)
            AND (parking_outline IS NULL OR
                 (parking_restricted IS TRUE AND NOT ST_IsEmpty(parking_outline::geometry)
                  AND ST_IsValid(parking_outline::geometry)))
        );
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS access_area_parking_outline_gist
    ON public.access_area USING gist (parking_outline);
COMMIT;
