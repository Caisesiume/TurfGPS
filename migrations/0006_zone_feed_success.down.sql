-- IRREVERSIBLE loss of the last successful poll. Roll back the service
-- first. After reapplying, results are stale until a poll commits again.
BEGIN;
SET LOCAL search_path = pg_catalog, public, pg_temp;
DROP TABLE IF EXISTS public.zone_feed_success;
COMMIT;
