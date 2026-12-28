package accessload

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Keep the reader's obligations separate from the published evidence. Only
// a proven empty drawing releases the area obligation, never the line.
func publishSiteMembers(ctx context.Context, tx pgx.Tx, members []SiteMember, undrawn []skipped) (int64, error) {
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE access_load_site (
		LIKE public.access_site_member, need_way boolean NOT NULL, need_area boolean NOT NULL
	) ON COMMIT DROP`); err != nil {
		return 0, fmt.Errorf("creating site staging table: %w", err)
	}
	empty := make(map[skipped]bool, len(undrawn))
	for _, key := range undrawn {
		empty[key] = true
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"pg_temp", "access_load_site"},
		[]string{"site_id", "osm_type", "osm_id", "site_keys", "member_keys", "has_perimeter", "parking", "need_way", "need_area"},
		pgx.CopyFromSlice(len(members), func(i int) ([]any, error) {
			m := &members[i]
			return []any{m.SiteID, string(m.Type), m.ID, m.Site[:], m.Own[:], m.Perimeter, m.Parking, m.Way, m.Area && !empty[skipped{m.Type, m.ID}]}, nil
		}))
	if err != nil {
		return 0, fmt.Errorf("staging site members: %w", err)
	}
	if n != int64(len(members)) {
		return 0, fmt.Errorf("staged %d of %d site members", n, len(members))
	}
	tag, err := tx.Exec(ctx, `INSERT INTO public.access_site_member
		(site_id, osm_type, osm_id, site_keys, member_keys, has_perimeter, parking)
		SELECT site_id, osm_type, osm_id, site_keys, member_keys, has_perimeter, parking
		  FROM pg_temp.access_load_site`)
	if err != nil {
		return 0, fmt.Errorf("writing site members: %w", err)
	}
	for _, check := range []struct{ what, query string }{
		{"membership evidence", checkSiteEvidence},
		{"way or area marking", checkSiteFeatures},
	} {
		var site, id int64
		var typ string
		err := tx.QueryRow(ctx, check.query).Scan(&site, &typ, &id)
		if err == nil {
			return 0, fmt.Errorf("site %d member %s/%d: missing or incorrect %s", site, typ, id, check.what)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return 0, fmt.Errorf("checking site %s: %w", check.what, err)
		}
	}
	if tag.RowsAffected() != n {
		return 0, fmt.Errorf("wrote %d of %d site members", tag.RowsAffected(), n)
	}
	return n, nil
}

// Use the same SQL classifier as the generated marked columns, independently
// of the reader's choice of effective keys.
func markedArray(name string) string {
	args := make([]string, len(Keys))
	for i := range Keys {
		args[i] = fmt.Sprintf("%s[%d]", name, i+1)
	}
	return "public.access_feature_marked(" + strings.Join(args, ", ") + ")"
}

var checkSiteEvidence = `
SELECT site_id, osm_type, osm_id
  FROM pg_temp.access_load_site s
  FULL JOIN public.access_site_member p USING (site_id, osm_type, osm_id)
 WHERE s.site_id IS NULL OR p.site_id IS NULL
    OR (s.site_keys, s.member_keys, s.has_perimeter, s.parking)
       IS DISTINCT FROM (p.site_keys, p.member_keys, p.has_perimeter, p.parking)
    OR NOT ` + markedArray("s.site_keys") + `
 ORDER BY s.site_id NULLS LAST
 LIMIT 1`

// A member can belong to several sites. A permissive result for one cannot
// cancel another site's restriction. Accept any one restrictive vector when
// the member is not independently marked, and otherwise require its own keys.
// Compare both the generated bit and the actual twelve values in each form.
var checkSiteFeatures = `
WITH vectors AS MATERIALIZED (
 SELECT s.*, CASE WHEN has_perimeter THEN site_keys ELSE ARRAY(
          SELECT coalesce(member_keys[i], site_keys[i])
            FROM generate_subscripts(site_keys, 1) AS k(i) ORDER BY i
        ) END AS combined
   FROM pg_temp.access_load_site s
  WHERE need_way OR need_area
), classified AS (
 SELECT v.*, ` + markedArray("member_keys") + ` AS own_marked,
        ` + markedArray("combined") + ` AS lent
   FROM vectors v
), candidates AS (
 SELECT c.*, own_marked OR bool_or(lent) OVER member AS expected,
        bool_or(need_way) OVER member AS check_way, bool_or(need_area) OVER member AS check_area,
        CASE WHEN own_marked OR NOT lent THEN member_keys ELSE combined END AS effective
   FROM classified c
 WINDOW member AS (PARTITION BY osm_type, osm_id)
)
SELECT min(c.site_id), c.osm_type, c.osm_id
  FROM candidates c
  LEFT JOIN public.access_way w ON c.check_way AND w.way_id = c.osm_id
  LEFT JOIN public.access_area a ON c.check_area AND a.osm_type = c.osm_type::char(1) AND a.osm_id = c.osm_id
 WHERE c.own_marked OR c.lent = c.expected
 GROUP BY c.osm_type, c.osm_id
HAVING bool_or(
       (NOT c.check_way OR (w.marked = c.expected AND ARRAY[` + featureColumns("w") + `] = c.effective))
   AND (NOT c.check_area OR (a.marked = c.expected AND ARRAY[` + featureColumns("a") + `] = c.effective))
) IS NOT TRUE
 LIMIT 1`

func featureColumns(alias string) string {
	cols := make([]string, len(Keys))
	for i, k := range Keys {
		cols[i] = alias + "." + column(k)
	}
	return strings.Join(cols, ", ")
}
