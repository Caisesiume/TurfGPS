-- #303, FR-142 to FR-144. The loader replaces this evidence in the
-- same transaction as the ways and areas. No geometry or barrier here.
-- Rollback: 0013_site_access.down.sql loses membership and skip history.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

CREATE TABLE IF NOT EXISTS public.access_site_member (
    site_id       bigint NOT NULL CHECK (site_id > 0),
    osm_type      text NOT NULL CHECK (osm_type IN ('n','w','r')),
    osm_id        bigint NOT NULL CHECK (osm_id > 0),
    site_keys     text[] NOT NULL CHECK (array_dims(site_keys) IS NOT DISTINCT FROM '[1:12]'),
    member_keys   text[] NOT NULL CHECK (array_dims(member_keys) IS NOT DISTINCT FROM '[1:12]'),
    has_perimeter boolean NOT NULL,
    parking       boolean NOT NULL,
    PRIMARY KEY (site_id, osm_type, osm_id)
);

-- Never backfill site_member_rows. NULL distinguishes an older publication
-- from a guarded load that found no members. Keep the current predecessor.
ALTER TABLE public.osm_extract_load
    ADD COLUMN IF NOT EXISTS site_member_rows bigint CHECK (site_member_rows >= 0),
    ADD COLUMN IF NOT EXISTS site_members_skipped bigint NOT NULL DEFAULT 0 CHECK (site_members_skipped >= 0);

DO $$
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF NOT EXISTS (
        SELECT FROM information_schema.columns
         WHERE table_schema='public' AND table_name='osm_extract_load'
           AND column_name='site_member_rows' AND data_type='bigint'
           AND is_nullable='YES' AND column_default IS NULL AND is_generated='NEVER'
    ) OR NOT EXISTS (
        SELECT FROM information_schema.columns
         WHERE table_schema='public' AND table_name='osm_extract_load'
           AND column_name='site_members_skipped' AND data_type='bigint'
           AND is_nullable='NO' AND column_default IN ('0', '''0''::bigint')
    ) THEN
        RAISE EXCEPTION 'incompatible site publication columns';
    END IF;
END $$;
COMMIT;
