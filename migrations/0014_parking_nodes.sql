-- #276. NULL is an unchecked legacy way. Only a checked way may publish [].
-- Rollback via 0014_parking_nodes.down.sql discards the node evidence.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;

ALTER TABLE public.stopping_way ADD COLUMN IF NOT EXISTS parking_nodes jsonb;

CREATE OR REPLACE FUNCTION public.valid_parking_nodes(nodes jsonb)
RETURNS boolean LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE
SET search_path = pg_catalog
AS $$
DECLARE
    node jsonb;
BEGIN
    IF jsonb_typeof(nodes) <> 'array' THEN RETURN false; END IF;
    FOR node IN SELECT value FROM jsonb_array_elements(nodes) LOOP
        IF jsonb_typeof(node) <> 'object' THEN RETURN false; END IF;
        -- Compare JSONB numbers as exact numerics. Require an integer token
        -- that the publisher and reader can both represent as a positive int64.
        IF (node - ARRAY['id','latitude','longitude','restricted'] = '{}'::jsonb
            AND jsonb_typeof(node->'id') = 'number'
            AND node->>'id' ~ '^[1-9][0-9]*$'
            AND node->'id' <= '9223372036854775807'::jsonb
            AND jsonb_typeof(node->'latitude') = 'number'
            AND node->'latitude' BETWEEN '-90'::jsonb AND '90'::jsonb
            AND jsonb_typeof(node->'longitude') = 'number'
            AND node->'longitude' BETWEEN '-180'::jsonb AND '180'::jsonb
            AND jsonb_typeof(node->'restricted') = 'boolean'
        ) IS NOT TRUE THEN RETURN false; END IF;
    END LOOP;
    RETURN true;
END $$;

DO $$
DECLARE
    violations bigint;
BEGIN
    SET CONSTRAINTS ALL IMMEDIATE;
    IF NOT EXISTS (
        SELECT FROM information_schema.columns
        WHERE table_schema='public' AND table_name='stopping_way'
          AND column_name='parking_nodes' AND data_type='jsonb'
          AND is_nullable='YES' AND column_default IS NULL AND is_generated='NEVER'
    ) THEN
        RAISE EXCEPTION 'incompatible stopping_way.parking_nodes';
    END IF;
    SELECT count(*) INTO violations FROM public.stopping_way
    WHERE parking_nodes IS NOT NULL AND NOT public.valid_parking_nodes(parking_nodes);
    RAISE NOTICE 'stopping_way parking_nodes violations: %', violations;
    IF violations <> 0 THEN RAISE EXCEPTION 'invalid existing parking evidence'; END IF;
    IF NOT EXISTS (SELECT FROM pg_constraint WHERE conrelid='public.stopping_way'::regclass
                   AND conname='stopping_way_parking_nodes_check') THEN
        ALTER TABLE public.stopping_way ADD CONSTRAINT stopping_way_parking_nodes_check
            CHECK (public.valid_parking_nodes(parking_nodes));
    END IF;
END $$;
COMMIT;
