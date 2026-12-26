//go:build postgis

package accessload

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestOfflineElevation(t *testing.T) {
	pool := migratedScratch(t, "turfgps_offline_elevation")
	ctx := t.Context()
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%x", sha256.Sum256(data))
	}
	// Two adjoining one-degree tiles at 85 N use a different column count.
	// The southern edge belongs to the northern row of the next tile.
	makeTile := func(south, width, height int) string {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "SET LOCAL postgis.gdal_enabled_drivers = 'GTiff'"); err != nil {
			t.Fatal(err)
		}
		var data []byte
		if err := tx.QueryRow(ctx, `
   SELECT ST_AsGDALRaster(ST_AddBand(ST_MakeEmptyRaster($1::int,3600,
    11-0.5::float8/$1::int,$2::int+1+0.5::float8/3600,
    CASE WHEN $1::int=2400 THEN 0.00041666666666666664::float8
         ELSE 1::float8/$1::int END,-1::float8/3600,0,0,4326),
    '32BF'::text,$3::float8,-9999),'GTiff',ARRAY['COMPRESS=DEFLATE'])`, width, south, height).Scan(&data); err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("Copernicus_DSM_COG_10_N%d_00_E011_00_DEM.tif", south)
		return write(name, data) + "  " + name + "\n"
	}
	first, second := makeTile(84, 720, -3), makeTile(85, 360, 0)
	path := filepath.Join(dir, "SHA256SUMS")
	load := func(manifest string) (string, int64, error) {
		t.Helper()
		digest := write("SHA256SUMS", []byte(manifest))
		count, err := elevation.Load(ctx, pool, path, digest)
		return digest, count, err
	}
	good, count, err := load(first + second)
	if err != nil || count != 261 {
		t.Fatalf("published %d %v", count, err)
	}
	if _, _, err := load(first + second); err == nil {
		t.Fatal("duplicate publication")
	}
	reader, err := elevation.New(pool, good)
	if err != nil {
		t.Fatal(err)
	}
	bad := first + strings.Repeat("0", 64) + second[64:]
	if _, _, err := load(bad); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("corrupt second tile: %v", err)
	}
	wrong := strings.Replace(second, "E011", "E012", 1)
	data, err := os.ReadFile(filepath.Join(dir, strings.TrimSpace(second[66:])))
	if err != nil {
		t.Fatal(err)
	}
	write(strings.TrimSpace(wrong[66:]), data)
	if _, _, err := load(wrong); err == nil || !strings.Contains(err.Error(), "invalid grid") {
		t.Fatalf("wrong tile location: %v", err)
	}
	var stored int64
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM public.elevation_block").Scan(&stored); err != nil || stored != count {
		t.Fatal(stored, err)
	}
	seam := 85 + 0.5/3600
	points := []planner.Point{{Latitude: seam, Longitude: 11.5}, {Latitude: seam + 0.00001, Longitude: 11.5}}
	values, err := reader.Read(ctx, points)
	if err != nil || len(values) != 2 || values[0].Metres == nil || *values[0].Metres != -3 || values[1].Metres == nil || *values[1].Metres != 0 || values[0].Cell.Width == values[1].Cell.Width {
		t.Fatalf("seam %+v %v", values, err)
	}
	// Match the native pixel width observed in the public N57 E011 tile.
	if _, _, err := load(makeTile(57, 360, 7)); err == nil || !strings.Contains(err.Error(), "invalid grid") {
		t.Fatalf("polar resolution at N57: %v", err)
	}
	if _, n, err := load(makeTile(57, 2400, 7)); err != nil || n != 551 {
		t.Fatalf("native rounding: %d %v", n, err)
	}
}
