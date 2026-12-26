//go:build postgis

package accessload

import (
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestElevationPublication(t *testing.T) {
	pool := migratedScratch(t, "turfgps_elevation_publication")
	ctx := t.Context()
	const fill = `
 INSERT INTO public.elevation_block(manifest_sha256,rast)
 SELECT repeat(d,64), ST_AddBand(ST_MakeEmptyRaster(2,2,x::float8,58,dx::float8,-0.5,0,0,4326),
 '32BF'::text,z::float8,-9999)
 FROM (VALUES
 ('a',11,0.5,0),('a',12,0.25,-3),('a',13,0.5,-9999),('a',14,0.5,9),('a',14,0.5,-9999),
 ('a',15,0.5,'NaN'::float8),('a',16,0.5,'Infinity'::float8),('a',17,0.5,3),('a',17,0.5,5),
 ('b',11,0.5,99),('b',18,0.5,21),('a',19,0.5,'-Infinity'::float8)
 ) AS tiles(d,x,dx,z)`
	if _, err := pool.Exec(ctx, fill); err != nil {
		t.Fatal(err)
	}
	reader, err := elevation.New(pool, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	pt := func(lon float64) planner.Point { return planner.Point{Longitude: lon, Latitude: 57.75} }
	pts := []planner.Point{pt(12.1), pt(11.25), pt(11.27), pt(11.75), pt(12), pt(12.1), pt(12.5), pt(13.25), pt(14.25), pt(15.25), pt(16.25), pt(17.25), pt(18.25)}
	pts = append(pts, pt(19.25))
	got, err := reader.Read(ctx, pts)
	if err != nil || len(got) != len(pts) {
		t.Fatal(got, err)
	}
	for i, s := range got {
		if s.At != pts[i] {
			t.Fatal(i, s)
		}
		if i >= 6 {
			if s.Metres != nil {
				t.Fatalf("visit %d filled a gap, overlap or invalid height: %v", i, *s.Metres)
			}
			continue
		}
		want := []float64{-3, 0, 0, 0, -3, -3}[i]
		if s.Metres == nil || *s.Metres != want || s.Cell.Manifest != strings.Repeat("a", 64) || s.Cell.Height != 0.5 {
			t.Fatal(i, s)
		}
	}
	if got[1].Cell != got[2].Cell || got[1].Cell == got[3].Cell || got[0].Cell != got[4].Cell || got[4].Cell != got[5].Cell || got[1].Cell.Width != 0.5 || got[4].Cell.Width != 0.25 {
		t.Fatal("lost cell identity or variable grid scale", got)
	}
	site := planner.GroundSite{
		Load: planner.AccessLoad{ID: 1, SHA256: strings.Repeat("c", 64)}, ZoneID: 3,
		Stop: planner.StoppingPosition{At: pt(11.25), DrivingWayID: 4}, Target: pt(13.25),
	}
	path := []planner.WalkSpan{
		{WayID: 5, From: site.Stop.At, To: pt(11.27)},
		{WayID: 6, From: pt(11.27), To: pt(12.1)},
		{WayID: 5, From: pt(12.1), To: site.Target},
	}
	walk, err := reader.ObserveWalk(ctx, site, path)
	if err != nil || walk.Site != site || walk.Manifest != strings.Repeat("a", 64) || len(walk.Spans) != len(path) {
		t.Fatal(walk, err)
	}
	for i, span := range walk.Spans {
		if span.Span != path[i] || span.Start.At != path[i].From || span.End.At != path[i].To || span.SameCell() != (i == 0) {
			t.Fatal(i, span)
		}
	}
	if walk.Spans[0].Start.Metres == nil || *walk.Spans[0].Start.Metres != 0 || walk.Spans[1].End.Metres == nil || *walk.Spans[1].End.Metres != -3 || walk.Spans[2].End.Metres != nil {
		t.Fatal(walk)
	}
	// All of these vertices fall outside publication b, despite coverage
	// elsewhere. The requested release must remain identifiable on its own.
	outside := []planner.WalkSpan{
		{WayID: 7, From: pt(15.1), To: pt(15.2)},
		{WayID: 8, From: pt(15.2), To: pt(15.3)},
	}
	other := site
	other.Stop.At, other.Target = outside[0].From, outside[1].To
	b, err := elevation.New(pool, strings.Repeat("b", 64))
	if err != nil {
		t.Fatal(err)
	}
	uncovered, err := b.ObserveWalk(ctx, other, outside)
	if err != nil || uncovered.Site != other || uncovered.Manifest != strings.Repeat("b", 64) || len(uncovered.Spans) != 2 {
		t.Fatal(uncovered, err)
	}
	for i, s := range uncovered.Spans {
		if s.Span != outside[i] || s.Start.Metres != nil || s.End.Metres != nil || s.SameCell() || s.Start.Cell != (elevation.Cell{}) || s.End.Cell != (elevation.Cell{}) {
			t.Fatal(i, s)
		}
	}
	if _, err := pool.Exec(ctx, "DROP TABLE public.elevation_block"); err != nil {
		t.Fatal(err)
	}
	if partial, err := reader.ObserveWalk(ctx, site, path); err == nil || partial.Spans != nil {
		t.Fatal(partial, err)
	}
	if partial, err := reader.Read(ctx, pts); err == nil || partial != nil {
		t.Fatalf("store failure returned %v %v", partial, err)
	}
}
