package elevation

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Offline import limits. A full grid has at most 180*360 file names.
// Even an uncompressed 3600 by 3600 Float32 band occupies under 50 MiB.
// Allow space for overviews, headers and compression overhead.
const (
	maxManifest = 16 << 20
	maxTile     = 128 << 20
)

type tile struct {
	name, digest string
	west, south  int
}

// The file name gives the southern edge. Use the edge nearer the
// equator for the absolute latitude band, so S50 pairs with N49.
// https://copernicus-dem-30m.s3.amazonaws.com/readme.html (GLO-30 Public).
func (t tile) columns() int {
	latitude := t.south
	if latitude < 0 {
		latitude = -latitude - 1
	}
	switch {
	case latitude < 50:
		return 3600
	case latitude < 60:
		return 2400
	case latitude < 70:
		return 1800
	case latitude < 80:
		return 1200
	case latitude < 85:
		return 720
	default:
		return 360
	}
}

var entry = regexp.MustCompile(`^([a-f0-9]{64})  (Copernicus_DSM_COG_10_([NS])([0-9]{2})_00_([EW])([0-9]{3})_00_DEM\.tif)$`)

func parseManifest(data []byte) ([]tile, error) {
	var files []tile
	var previous string
	for i, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		m := entry.FindStringSubmatch(line)
		if m == nil || m[2] <= previous {
			return nil, fmt.Errorf("invalid, duplicate or unsorted tile at line %d", i+1)
		}
		y, _ := strconv.Atoi(m[4])
		x, _ := strconv.Atoi(m[6])
		if m[3] == "S" {
			y = -y
		}
		if m[5] == "W" {
			x = -x
		}
		if y < -90 || y >= 90 || x < -180 || x >= 180 || (y == 0 && m[3] == "S") || (x == 0 && m[5] == "W") {
			return nil, fmt.Errorf("invalid tile location at line %d", i+1)
		}
		files = append(files, tile{m[2], m[1], x, y})
		previous = m[2]
	}
	return files, nil
}

func verified(root *os.Root, name, digest string, limit int64) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
		return nil, fmt.Errorf("invalid size or type for %s", name)
	}
	data, err := io.ReadAll(io.LimitReader(f, info.Size()+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != info.Size() || fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return nil, fmt.Errorf("checksum mismatch for %s", name)
	}
	return data, nil
}

// Load publishes a verified local collection atomically in the offline
// build database. The caller pins the exact manifest bytes, including line
// endings. Never enable external raster files or fetch data on the server.
func Load(ctx context.Context, pool *pgxpool.Pool, path, digest string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if _, err := New(pool, digest); err != nil {
		return 0, err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }()
	data, err := verified(root, filepath.Base(path), digest, maxManifest)
	if err != nil {
		return 0, err
	}
	files, err := parseManifest(data)
	if err != nil {
		return 0, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
 SET LOCAL search_path=pg_catalog,public,pg_temp;
 SET LOCAL postgis.enable_outdb_rasters = off;
 SET LOCAL postgis.gdal_enabled_drivers = 'GTiff';
 LOCK TABLE public.elevation_block IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return 0, err
	}
	var exists bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM public.elevation_block WHERE manifest_sha256=$1)", digest).Scan(&exists); err != nil {
		return 0, err
	}
	if exists {
		return 0, errors.New("elevation publication already exists")
	}
	var total int64
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		raw, err := verified(root, f.name, f.digest, maxTile)
		if err != nil {
			return 0, err
		}
		var blocks, expected int64
		if err := tx.QueryRow(ctx, insertTile, raw, f.west, f.south, digest, f.columns()).Scan(&blocks, &expected); err != nil {
			return 0, fmt.Errorf("loading %s: %w", f.name, err)
		}
		if blocks == 0 || blocks != expected {
			return 0, fmt.Errorf("invalid grid or incomplete tile %s", f.name)
		}
		total += blocks
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return total, nil
}

// Native GLO-30 public COGs retain the north and west sample centres.
// Validate that convention without overriding a file's CRS or resampling.
// Migration 0011 checks the pixel format and orientation of every block.
const insertTile = `
WITH decoded AS MATERIALIZED (
 SELECT ST_FromGDALRaster($1::bytea) AS r
), valid AS MATERIALIZED (
 SELECT r FROM decoded
 WHERE ST_SRID(r)=4326 AND ST_NumBands(r)=1 AND ST_BandPixelType(r,1)='32BF'
   AND ST_Width(r)=$5::int AND ST_Height(r)=3600
   AND ST_SkewX(r)=0 AND ST_SkewY(r)=0
   -- One binary64 epsilon over the full degree. The public N57 E011
   -- pixel width is one representable step below the reciprocal of 2400.
   AND abs(ST_ScaleX(r)*ST_Width(r)-1)<=power(2::float8,-52)
   AND abs(ST_ScaleY(r)*ST_Height(r)+1)<=power(2::float8,-52)
   AND ST_UpperLeftX(r)=$2::float8-ST_ScaleX(r)/2
   AND ST_UpperLeftY(r)=$3::float8+1-ST_ScaleY(r)/2
), inserted AS (
 INSERT INTO public.elevation_block(manifest_sha256,rast)
 SELECT $4,ST_Tile(r,128,128,false) FROM valid RETURNING id
)
SELECT (SELECT count(*) FROM inserted),
       COALESCE((SELECT ((ST_Width(r)+127)/128)*((ST_Height(r)+127)/128) FROM valid),0)`
