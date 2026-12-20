-- Include from a verify file with \i migrations/access_marked.verify.sql.
-- Run on the loaded copy before adding any test rows.
CREATE OR REPLACE FUNCTION pg_temp.verify_access_marked() RETURNS void
LANGUAGE plpgsql AS $fn$
DECLARE
    feature text;
    stale boolean;
BEGIN
    FOREACH feature IN ARRAY ARRAY['access_way', 'access_barrier', 'access_area'] LOOP
        EXECUTE format($query$
            SELECT EXISTS (
                SELECT FROM public.%I
                 WHERE marked IS DISTINCT FROM public.access_feature_marked(
                     motorcar, motor_vehicle, vehicle, access,
                     motorcar_forward, motor_vehicle_forward, vehicle_forward, access_forward,
                     motorcar_backward, motor_vehicle_backward, vehicle_backward, access_backward)
            )
        $query$, feature) INTO stale;
        IF stale THEN
            RAISE EXCEPTION 'public.%.marked is stale', feature;
        END IF;
    END LOOP;
END
$fn$;

SELECT pg_temp.verify_access_marked();
