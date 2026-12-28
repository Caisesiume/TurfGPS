-- #303. Disposable CI database only.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

SELECT table_name, column_name, udt_name, is_nullable, column_default
FROM information_schema.columns WHERE table_schema='public'
  AND table_name IN ('access_site_member','osm_extract_load')
ORDER BY table_name, ordinal_position;
SELECT conrelid::regclass, pg_get_constraintdef(oid) FROM pg_constraint
WHERE conrelid IN ('public.access_site_member'::regclass,'public.osm_extract_load'::regclass);
SELECT tgrelid::regclass, pg_get_triggerdef(oid) FROM pg_trigger
WHERE tgrelid IN ('public.access_site_member'::regclass,'public.osm_extract_load'::regclass);

-- Only the upgrade job has a pre-migration snapshot. The ordinary migration
-- runner executes this file independently on an already migrated database.
\if :{?site_upgrade}
DO $$
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF (SELECT count(*) FROM pg_temp.site_legacy) <> 2
       OR (SELECT count(*) FROM public.osm_extract_load) <> 2
       OR EXISTS (
           SELECT FROM pg_temp.site_legacy old_load
           LEFT JOIN public.osm_extract_load l USING (id)
           WHERE (to_jsonb(l) - 'site_member_rows' - 'site_members_skipped')
                 IS DISTINCT FROM to_jsonb(old_load)
              OR l.site_member_rows IS NOT NULL OR l.site_members_skipped IS DISTINCT FROM 0
       ) THEN
        RAISE EXCEPTION '0013 changed legacy history, certified an obsolete load or backfilled site evidence';
    END IF;
    -- Same selection and skip total as accessload.predecessorSkips.
    IF NOT EXISTS (
        SELECT FROM (SELECT * FROM public.osm_extract_load ORDER BY current DESC, id DESC LIMIT 1) p
        JOIN pg_temp.site_legacy old_load USING (id)
        WHERE old_load.current AND p.current AND p.classification_revision='RD-088'
          AND p.areas_skipped + p.ways_skipped + p.site_members_skipped = 5
    ) OR NOT EXISTS (SELECT FROM public.access_way WHERE way_id=303 AND access='private')
      OR EXISTS (SELECT FROM public.access_site_member) THEN
        RAISE EXCEPTION '0013 lost the current predecessor, its skip baseline or its feature evidence';
    END IF;
END $$;
\endif

TRUNCATE public.access_site_member;
DO $$
DECLARE
    load_id bigint;
    keys text[] := ARRAY['private',NULL,'yes','customers','a','b','c','d','e','f','g','h'];
    absent text[] := array_fill(NULL::text, ARRAY[12]);
    invalid text[];
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    INSERT INTO public.osm_extract_load
        (extract_sha256,way_features,way_rows,barrier_features,barrier_rows,
         barrier_way_rows,way_exit_rows,area_features,area_rows,classification_revision)
    VALUES (repeat('a',64),1,1,0,0,0,0,0,0,'RD-088') RETURNING id INTO load_id;
    IF NOT EXISTS (SELECT FROM public.osm_extract_load WHERE id=load_id
                   AND site_member_rows IS NULL AND site_members_skipped=0) THEN
        RAISE EXCEPTION 'an insert omitting site counts acquired site evidence';
    END IF;
    UPDATE public.osm_extract_load SET site_member_rows=4, site_members_skipped=1 WHERE id=load_id;
    BEGIN
        UPDATE public.osm_extract_load SET site_member_rows=-1 WHERE id=load_id;
        RAISE EXCEPTION 'accepted negative membership count';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE public.osm_extract_load SET site_members_skipped=-1 WHERE id=load_id;
        RAISE EXCEPTION 'accepted negative skip count';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    INSERT INTO public.access_site_member VALUES
        (1,'n',7,keys,absent,true,true), (1,'w',7,keys,absent,true,false),
        (1,'r',7,keys,absent,true,true), (2,'w',7,keys,absent,false,false);
    IF (SELECT count(*) FROM public.access_site_member
        WHERE site_keys=keys AND member_keys=absent) <> 4 THEN
        RAISE EXCEPTION 'lost membership or raw keys';
    END IF;
    BEGIN
        INSERT INTO public.access_site_member VALUES (1,'w',7,keys,keys,true,true);
        RAISE EXCEPTION 'accepted duplicate membership';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO public.access_site_member VALUES (1,'x',7,keys,keys,true,true);
        RAISE EXCEPTION 'accepted unknown namespace';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    FOR invalid IN SELECT v FROM (VALUES ('{}'::text[]), (keys[1:11]),
                                         (array_fill('yes'::text, ARRAY[3,4]))) AS bad(v)
    LOOP
        BEGIN
            INSERT INTO public.access_site_member VALUES (3,'w',7,invalid,keys,false,false);
            RAISE EXCEPTION 'accepted malformed site keys';
        EXCEPTION WHEN check_violation THEN NULL;
        END;
        BEGIN
            INSERT INTO public.access_site_member VALUES (3,'w',7,keys,invalid,false,false);
            RAISE EXCEPTION 'accepted malformed member keys';
        EXCEPTION WHEN check_violation THEN NULL;
        END;
    END LOOP;
END $$;
ROLLBACK;
