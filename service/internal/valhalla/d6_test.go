//go:build d6 && valhalla

package valhalla

import (
	"encoding/binary"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/airbusgeo/godal"
	"github.com/jackc/pgx/v5"
)

func TestD6(t *testing.T) {
	ctx := t.Context()
	check := func(e error) {
		if e != nil {
			t.Fatal(e)
		}
	}
	c, e := New(engineUnderTest(t), 30*time.Second)
	check(e)
	conn, e := pgx.Connect(ctx, "host=127.0.0.1 dbname=d6 sslmode=disable")
	check(e)
	defer conn.Close(ctx)
	godal.RegisterAll()
	ds, e := godal.Open("/tmp/d6.tif")
	check(e)
	defer ds.Close()
	g, e := ds.GeoTransform()
	check(e)
	t.Log("D6 geotransform", g)
	band := ds.Bands()[0]
	raw, e := os.Open("/tmp/d6.bin")
	check(e)
	defer raw.Close()
	stops := []planner.Point{westEnd, alongTheStreet[0], alongTheStreet[3], eastEnd}
	var points []planner.Point
	paths, exact, retrace, same, total := 0, 0, 0, 0, 0
	cell := func(p planner.Point) int {
		x := int(math.Floor((p.Longitude - g[0]) / g[1]))
		y := int(math.Floor((p.Latitude - g[3]) / g[5]))
		if x < 0 || y < 0 || x >= 2400 || y >= 3600 {
			t.Fatal(p)
		}
		return x + 2400*y
	}
	for i, a := range stops {
		for _, b := range stops[i+1:] {
			out, e := c.PedestrianPath(ctx, a, b)
			if e != nil {
				t.Log("D6 missing", e)
				continue
			}
			back, e := c.PedestrianPath(ctx, b, a)
			if e != nil {
				t.Log("D6 missing", e)
				continue
			}
			paths++
			first, last := joined(out.Edges), joined(back.Edges)
			gap := func(x, y planner.Point) float64 {
				var d float64
				check(conn.QueryRow(ctx, "SELECT ST_Distance(ST_MakePoint($1,$2)::geography,ST_MakePoint($3,$4)::geography)", x.Longitude, x.Latitude, y.Longitude, y.Latitude).Scan(&d))
				return d
			}
			t.Logf("D6 pair%d endpoint gaps m %.4f %.4f %.4f %.4f", paths, gap(a, first[0]), gap(b, first[len(first)-1]), gap(b, last[0]), gap(a, last[len(last)-1]))
			if first[0] == a && first[len(first)-1] == b && last[0] == b && last[len(last)-1] == a {
				exact++
			}
			type span struct {
				way      int64
				from, to planner.Point
			}
			spans := func(p planner.PedestrianPath, rev bool) []span {
				var s []span
				for _, edge := range p.Edges {
					for j := 1; j < len(edge.Shape); j++ {
						x, y := edge.Shape[j-1], edge.Shape[j]
						if rev {
							x, y = y, x
						}
						s = append(s, span{edge.WayID, x, y})
						total++
						if cell(x) == cell(y) {
							same++
						}
					}
				}
				if rev {
					slices.Reverse(s)
				}
				return s
			}
			if slices.Equal(spans(out, false), spans(back, true)) {
				retrace++
			}
			points = append(points, first...)
			points = append(points, last...)
		}
	}
	if paths == 0 {
		t.Fatal("no paths")
	}
	var lon, lat []float64
	cells := map[int]bool{}
	for _, p := range points {
		cells[cell(p)] = true
		lon = append(lon, p.Longitude)
		lat = append(lat, p.Latitude)
	}
	t.Logf("D6 pairs=%d/6 exact=%d retraced=%d vertices=%d cells=%d same=%d/%d", paths, exact, retrace, len(points), len(cells), same, total)
	var sizes int64
	check(conn.QueryRow(ctx, "SELECT pg_total_relation_size('d6')").Scan(&sizes))
	t.Log("D6 postgis bytes", sizes)
	var truth []float32
	for _, name := range []string{"godal", "prepared", "postgis", "grouped"} {
		var samples []time.Duration
		for iter := 0; iter <= 100; iter++ {
			start := time.Now()
			vals := make([]float32, len(points))
			if name == "postgis" || name == "grouped" {
				xs, ys := lon, lat
				which := make([]int, len(points))
				if name == "grouped" {
					xs, ys = nil, nil
					index := map[int]int{}
					for i, p := range points {
						k := cell(p)
						idx, found := index[k]
						if !found {
							idx = len(xs)
							index[k] = idx
							xs = append(xs, p.Longitude)
							ys = append(ys, p.Latitude)
						}
						which[i] = idx
					}
				}
				rows, err := conn.Query(ctx, `SELECT ST_Value(r.rast,p.pt) FROM
     (SELECT ST_SetSRID(ST_MakePoint(x,y),4326) pt,n FROM unnest($1::float8[],$2::float8[]) WITH ORDINALITY AS t(x,y,n)) p
     JOIN d6 r ON ST_ConvexHull(r.rast) && p.pt
     ORDER BY p.n`, xs, ys)
				check(err)
				n := 0
				for rows.Next() {
					check(rows.Scan(&vals[n]))
					n++
				}
				check(rows.Err())
				if n != len(xs) {
					t.Fatal(n)
				}
				if name == "grouped" {
					heights := slices.Clone(vals[:n])
					for i, j := range which {
						vals[i] = heights[j]
					}
				}
			} else {
				for i, p := range points {
					k := cell(p)
					if name == "godal" {
						check(band.Read(k%2400, k/2400, vals[i:i+1], 1, 1))
					} else {
						var buf [4]byte
						_, err := raw.ReadAt(buf[:], int64(k*4))
						check(err)
						vals[i] = math.Float32frombits(binary.LittleEndian.Uint32(buf[:]))
					}
				}
			}
			duration := time.Since(start)
			if truth == nil {
				truth = vals
			}
			if !slices.Equal(truth, vals) {
				t.Fatalf("D6 mismatch %s", name)
			}
			if iter == 0 {
				t.Log("D6 first", name, duration)
			} else {
				samples = append(samples, duration)
			}
		}
		slices.Sort(samples)
		t.Log("D6 warm", name, "p50", samples[49], "p95", samples[94])
	}
}
