//go:build postgis

package accessstore

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestRestrictedParkingPostGIS(t *testing.T) {
	ctx := t.Context()
	raw := os.Getenv("TURFGPS_TEST_DATABASE_URL")
	if raw == "" {
		t.Fatal("requires a local PostGIS scratch database")
	}
	cfg, err := pgx.ParseConfig(raw)
	if err != nil || (cfg.Host != "localhost" && cfg.Host != "127.0.0.1" && cfg.Host != "::1") {
		t.Fatal("requires loopback database")
	}
	cfg.Fallbacks = nil
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	// Use a private schema so a second session can publish a replacement.
	schema := fmt.Sprintf("notice_278_%d", conn.PgConn().PID())
	// The first outline has a hole. The second covers only part of that hole.
	_, err = tx.Exec(ctx, `
 CREATE SCHEMA `+schema+`; SET LOCAL search_path TO `+schema+`, public;
 CREATE TABLE access_way AS SELECT 1 AS id;
 CREATE TABLE access_barrier(id int);
 CREATE TABLE access_barrier_way(id int);
 CREATE TABLE access_way_exit(id int);
 CREATE TABLE access_site_member(id int);
 CREATE TABLE osm_extract_load AS
 SELECT 1::bigint AS id, 'digest'::text AS extract_sha256, true AS current,
        'RD-088'::text AS classification_revision, 1 AS way_rows, 0 AS barrier_rows,
        0 AS barrier_way_rows, 0 AS way_exit_rows, 0 AS site_member_rows, 6 AS area_rows;
 CREATE TABLE access_area(
   geom geography(MultiPolygon,4326), marked boolean, parking_restricted boolean,
   parking_outline geography(MultiPolygon,4326));
 CREATE INDEX parking_exact ON access_area USING gist(parking_outline);
 CREATE INDEX parking_broad ON access_area USING gist(geom);
 INSERT INTO access_area VALUES
 ('MULTIPOLYGON(((1 0,7 0,7 6,1 6,1 0)))',true,true,
  'MULTIPOLYGON(((1 0,7 0,7 6,1 6,1 0),(2 2,2 4,6 4,6 2,2 2)))'),
 ('MULTIPOLYGON(((4 2,6 2,6 4,4 4,4 2)))',true,true,
  'MULTIPOLYGON(((4 2,6 2,6 4,4 4,4 2)))'),
 ('MULTIPOLYGON(((6 1,9 1,9 5,6 5,6 1)))',true,NULL,NULL),
 ('MULTIPOLYGON(((10 1,11 1,11 5,10 5,10 1)))',true,true,NULL),
 ('MULTIPOLYGON(((12 1,13 1,13 5,12 5,12 1)))',true,false,NULL),
 ('MULTIPOLYGON(((14 1,15 1,15 5,14 5,14 1)))',false,NULL,NULL);
`)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := conn.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	query := strings.ReplaceAll(restrictedParkingQuery, "public.", schema+".")
	tx, err = conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL search_path TO "+schema+", public; SET LOCAL enable_seqscan = off"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		lon  float64
		want bool
		err  error
	}{
		{"outside", 0, false, nil},
		{"boundary", 1, true, nil},
		{"interior", 1.5, true, nil},
		{"hole", 3, false, nil},
		{"independent restriction inside hole", 5, true, nil},
		{"positive overlapping legacy", 6.5, true, nil},
		{"legacy marked", 8, false, ErrUnchecked},
		{"unsupported", 10.5, false, ErrUnchecked},
		{"other marking", 12.5, false, nil},
		{"legacy unmarked", 14.5, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, load, err := readRestrictedParking(tx.QueryRow(ctx, query, tc.lon, 3.0))
			if err == nil && (load.ID != 1 || load.SHA256 != "digest") {
				t.Fatalf("load=%v", load)
			}
			if got != tc.want || !errors.Is(err, tc.err) {
				t.Fatalf("got (%v,%v), want (%v,%v)", got, err, tc.want, tc.err)
			}
		})
	}
	var plan []byte
	if err := tx.QueryRow(ctx, "EXPLAIN (FORMAT JSON) "+query, 1.5, 3.0).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	for _, index := range []string{"parking_exact", "parking_broad"} {
		if !strings.Contains(string(plan), index) {
			t.Errorf("missing %s in %s", index, plan)
		}
	}
	for _, change := range []string{
		"UPDATE osm_extract_load SET current=false",
		"UPDATE osm_extract_load SET classification_revision='old'",
		"UPDATE osm_extract_load SET area_rows=NULL",
		"UPDATE osm_extract_load SET site_member_rows=NULL",
		"UPDATE osm_extract_load SET way_rows=0; DELETE FROM access_way",
		"DELETE FROM access_way",
		"INSERT INTO access_barrier VALUES(1)",
		"INSERT INTO access_barrier_way VALUES(1)",
		"INSERT INTO access_way_exit VALUES(1)",
		"INSERT INTO access_site_member VALUES(1)",
		"DELETE FROM access_area WHERE NOT marked",
	} {
		if _, err := tx.Exec(ctx, "SAVEPOINT healthy; "+change); err != nil {
			t.Fatal(err)
		}
		got, _, err := readRestrictedParking(tx.QueryRow(ctx, query, 1.5, 3.0))
		if got || err == nil {
			t.Errorf("%s returned %v, %v", change, got, err)
		}
		if _, err := tx.Exec(ctx, "ROLLBACK TO healthy; RELEASE healthy"); err != nil {
			t.Fatal(err)
		}
	}

	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	t.Run("concurrent same-file publication", func(t *testing.T) {
		writer, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer writer.Close(ctx)

		// Hold a pre-TRUNCATE snapshot without locking the feature tables.
		old, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
		if err != nil {
			t.Fatal(err)
		}
		defer old.Rollback(ctx)
		identity := strings.ReplaceAll(noticePublicationQuery, "public.", schema+".")
		var id int64
		var sha string
		if err := old.QueryRow(ctx, identity).Scan(&id, &sha); err != nil || id != 1 || sha != "digest" {
			t.Fatalf("before: %d %q %v", id, sha, err)
		}

		// One simple-query batch commits all replacements atomically.
		if _, err := writer.Exec(ctx, `SET LOCAL search_path TO `+schema+`;
 SET LOCAL lock_timeout='3s';
 CREATE TEMP TABLE saved AS TABLE access_area;
 TRUNCATE access_site_member, access_way_exit, access_barrier_way, access_area, access_barrier, access_way;
 INSERT INTO access_way VALUES (1);
 INSERT INTO access_area SELECT * FROM saved;
 UPDATE osm_extract_load SET current=false;
 INSERT INTO osm_extract_load SELECT 2,extract_sha256,true,classification_revision,way_rows,barrier_rows,
 barrier_way_rows,way_exit_rows,site_member_rows,area_rows FROM osm_extract_load WHERE id=1;`); err != nil {
			t.Fatal(err)
		}
		if got, _, err := readRestrictedParking(old.QueryRow(ctx, query, 1.5, 3.0)); got || !errors.Is(err, ErrEmpty) {
			t.Fatalf("old snapshot: %v %v", got, err)
		}
		if err := old.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRow(ctx, identity).Scan(&id, &sha); err != nil || id != 2 || sha != "digest" {
			t.Fatalf("after: %d %q %v", id, sha, err)
		}
		got, load, err := readRestrictedParking(conn.QueryRow(ctx, query, 1.5, 3.0))
		if !got || err != nil || load.ID != id || load.SHA256 != sha {
			t.Fatalf("new snapshot: %v %+v %v", got, load, err)
		}
	})
}
