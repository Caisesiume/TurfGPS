package accessload

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Only the full file reader supplies independent outlines. Keep a private
// copy to detect a substituted feature or a changed hole even at equal counts.
func publishParking(ctx context.Context, tx pgx.Tx, rec Record, areas []parkingArea) error {
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE staged_parking_area (
   osm_type char(1) NOT NULL, osm_id bigint NOT NULL, wkt text NOT NULL,
   PRIMARY KEY (osm_type, osm_id)
 ) ON COMMIT DROP`); err != nil {
		return err
	}
	want := int64(len(areas))
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"pg_temp", "staged_parking_area"},
		[]string{"osm_type", "osm_id", "wkt"}, pgx.CopyFromSlice(len(areas), func(i int) ([]any, error) {
			a := areas[i]
			return []any{string(a.kind), a.id, a.wkt}, nil
		}))
	if err != nil {
		return err
	}
	if n != want {
		return fmt.Errorf("staged %d of %d parking areas", n, want)
	}

	tag, err := tx.Exec(ctx, `
 INSERT INTO public.parking_area (load_id,osm_type,osm_id,geom)
 SELECT $1,osm_type,osm_id,ST_GeomFromText(wkt,4326)
 FROM pg_temp.staged_parking_area`, rec.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != want {
		return fmt.Errorf("wrote %d of %d parking areas", tag.RowsAffected(), want)
	}

	// Read back after statement triggers. A missing side of the join, an
	// extra load or a changed geometry must abort the whole swap.
	var ok bool
	err = tx.QueryRow(ctx, `
 SELECT count(*) = $2 AND count(*) FILTER (
   WHERE p.load_id = $1 AND ST_IsValid(p.geom,0) AND NOT ST_IsEmpty(p.geom)
     AND ST_AsEWKB(p.geom) = ST_AsEWKB(ST_GeomFromText(s.wkt,4326))
 ) = $2
 FROM pg_temp.staged_parking_area s
 FULL JOIN public.parking_area p USING (osm_type,osm_id)`, rec.ID, want).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("stored parking areas differ from the full extract")
	}

	// Seal last, including a verified empty set. Writes to parking_area
	// invalidate the seal independently of the access and area run tables.
	tag, err = tx.Exec(ctx, `
 INSERT INTO public.parking_publication (load_id,area_rows)
 SELECT id,$2 FROM public.osm_extract_load
 WHERE id=$1 AND current AND extract_sha256=$3 AND classification_revision='RD-088'
   AND site_member_rows=$4 AND site_member_rows=(SELECT count(*) FROM public.access_site_member)`,
		rec.ID, want, rec.SHA256, rec.SiteMemberRows)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("could not seal parking areas for the current load")
	}
	err = tx.QueryRow(ctx, `SELECT count(*)=1 AND bool_and(load_id=$1 AND area_rows=$2)
 FROM public.parking_publication`, rec.ID, want).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("incorrect parking publication")
	}
	return nil
}
