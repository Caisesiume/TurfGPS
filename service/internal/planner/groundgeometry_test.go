package planner

import (
	"context"
	"math"
	"os"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// Keep the tiny committed extract in memory in this test only.
type groundExtract struct{ GroundGeometry }

func (*groundExtract) Header(osmpbf.Header) error     { return nil }
func (*groundExtract) Relation(osmpbf.Relation) error { return nil }
func (g *groundExtract) Node(n osmpbf.Node) error     { g.Nodes[n.ID] = n; return nil }
func (g *groundExtract) Way(w osmpbf.Way) error {
	if w.ID == 48295491 {
		g.Ways[w.ID] = w
	}
	return nil
}

func TestGroundLinkGoteborg(t *testing.T) {
	t.Parallel()
	f, err := os.Open("../valhalla/testdata/goteborg-inom-vallgraven.osm.pbf")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	load := AccessLoad{ID: 1, SHA256: testExtract}
	g := groundExtract{GroundGeometry{Load: load, Ways: make(map[int64]osmpbf.Way), Nodes: make(map[int64]osmpbf.Node)}}
	if err := osmpbf.Read(f, &g); err != nil {
		t.Fatal(err)
	}
	w := g.Ways[48295491]
	s, ok := GroundWay(load, w)
	if !ok || !s.NeedsDetail() {
		t.Fatal("expected a surface car park")
	}
	// Synthetic link inside the mapped lot. Geometry alone cannot
	// establish continuous ground or grant a service stop.
	site := GroundSite{Load: load, Stop: StoppingPosition{At: Point{57.71039, 11.97289}}, Target: Point{57.7104, 11.9729}}
	e := GroundEvidence{Site: site, Surface: s, Geometry: &g.GroundGeometry, ConflictsClear: true}
	if !g.covers(s, site) || e.continuousSurface() {
		t.Fatal("expected coverage without parking corroboration")
	}
	site.Target.Longitude = 11.9733
	if g.covers(s, site) {
		t.Fatal("link leaves the lot")
	}
}

func sampleGeometry(site GroundSite) *GroundGeometry {
	w, r := sampleSurfaceWay(), sampleSurfaceRelation()
	g := &GroundGeometry{Load: site.Load, Relations: map[int64]osmpbf.Relation{r.ID: r}, Ways: map[int64]osmpbf.Way{
		w.ID: w, 14: {ID: 14, Nodes: w.Nodes}, 15: {ID: 15, Nodes: []int64{4, 5, 6, 4}},
	}, Nodes: make(map[int64]osmpbf.Node)}
	x, y := site.Stop.At.Longitude, site.Stop.At.Latitude
	for i, offset := range [][2]float64{{-10, -10}, {10, -10}, {0, 10}, {2, -2}, {3, -2}, {2, -1}} {
		id := int64(i + 1)
		g.Nodes[id] = osmpbf.Node{ID: id, Longitude: x + offset[0]/1000, Latitude: y + offset[1]/1000}
	}
	return g
}

func TestGroundRingSelfContact(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		lat  float64
		want AccessClass
	}{
		{"contact", 56.9998, AccessUncertain},
		{"gap", 56.999801, AccessDirectRoad},
		{"crossing", 56.999799, AccessUncertain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, checks := directSiteFixture(t)
			checks.Walk = nil
			checks.ground = func(ctx context.Context, s GroundSite) (GroundEvidence, error) {
				e, err := sampleGround(ctx, s)
				g := e.Geometry
				w := g.Ways[72]
				w.Nodes = []int64{1, 2, 3, 4, 5, 1}
				g.Ways[w.ID] = w
				e.Surface, _ = GroundWay(s.Load, w)
				for i, p := range []Point{{56.9997, 11.0996}, {56.9999, 11.1002}, {57.0008, 11.1002}, {tc.lat, 11.0999}, {57.0008, 11.0996}} {
					id := int64(i + 1)
					g.Nodes[id] = osmpbf.Node{ID: id, Latitude: p.Latitude, Longitude: p.Longitude}
				}
				return e, err
			}
			got, err := b.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 {
				t.Fatalf("classification %v", err)
			}
			c := got[0].Candidate()
			_, priced := c.Estimate()
			if c.Class() != tc.want || priced != (tc.want == AccessDirectRoad) {
				t.Fatalf("class %v, priced %v", c.Class(), priced)
			}
		})
	}
}

func TestGroundAmbiguitiesStayUnpriced(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"sloped edge", "nested", "nested rotated", "disjoint"} {
		t.Run(name, func(t *testing.T) {
			b, checks := directSiteFixture(t)
			checks.Walk = nil
			checks.ground = func(ctx context.Context, s GroundSite) (GroundEvidence, error) {
				e, err := sampleGround(ctx, s)
				g := e.Geometry
				if name == "sloped edge" {
					g.Nodes[1] = osmpbf.Node{ID: 1, Longitude: 11.0997, Latitude: 56.9999}
					g.Nodes[2] = osmpbf.Node{ID: 2, Longitude: 11.1003, Latitude: 57.0001}
					g.Nodes[3] = osmpbf.Node{ID: 3, Longitude: 11.1, Latitude: 57.001}
					return e, err
				}
				r := g.Relations[75]
				r.Members = append(r.Members, osmpbf.Member{Type: osmpbf.MemberWay, Ref: 16, Role: "inner"})
				g.Relations[75] = r
				g.Nodes[7] = osmpbf.Node{ID: 7, Longitude: 11.1023, Latitude: 56.9981}
				g.Nodes[8] = osmpbf.Node{ID: 8, Longitude: 11.1021, Latitude: 56.9983}
				refs := []int64{4, 7, 8, 4}
				if name == "nested rotated" {
					refs = []int64{7, 8, 4, 7}
				}
				if name == "disjoint" {
					refs = []int64{9, 7, 8, 9}
					g.Nodes[9] = osmpbf.Node{ID: 9, Longitude: 11.098, Latitude: 56.998}
					g.Nodes[7] = osmpbf.Node{ID: 7, Longitude: 11.0983, Latitude: 56.9981}
					g.Nodes[8] = osmpbf.Node{ID: 8, Longitude: 11.0981, Latitude: 56.9983}
				}
				g.Ways[16] = osmpbf.Way{ID: 16, Nodes: refs}
				e.Surface, _ = GroundRelation(s.Load, r)
				return e, err
			}
			got, err := b.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 {
				t.Fatalf("classification %v", err)
			}
			c := got[0].Candidate()
			_, priced := c.Estimate()
			if priced != (name == "disjoint") || (!priced && c.Class() != AccessUncertain) {
				t.Fatalf("class %v, priced %v", c.Class(), priced)
			}
		})
	}
}

func TestGroundLinkPolygon(t *testing.T) {
	t.Parallel()
	load := AccessLoad{ID: 1, SHA256: testExtract}
	for _, tc := range []struct {
		name     string
		from, to Point
		change   func(*GroundGeometry)
		want     bool
	}{
		{"inside", Point{-2, -2}, Point{-2, 2}, nil, true},
		{"coincident", Point{2, 2}, Point{2, 2}, nil, true},
		{"hole", Point{0, -2}, Point{0, 2}, nil, false},
		{"coincident in hole", Point{}, Point{}, nil, false},
		{"on outer edge", Point{-4, 0}, Point{-4, 0}, nil, false},
		{"along hole", Point{1, -2}, Point{1, 2}, nil, false},
		{"tangent to hole corner", Point{0, 2}, Point{2, 0}, nil, false},
		{"outside", Point{2, 2}, Point{2, 5}, nil, false},
		{"missing node", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) { delete(g.Nodes, 6) }, false},
		{"wrong node", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) { g.Nodes[6] = g.Nodes[2] }, false},
		{"bad coordinate", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) { g.Nodes[6] = osmpbf.Node{ID: 6, Latitude: math.NaN()} }, false},
		{"missing hole", Point{0, -2}, Point{0, 2}, func(g *GroundGeometry) { delete(g.Ways, 15) }, false},
		{"omitted ring", Point{0, -2}, Point{0, 2}, func(g *GroundGeometry) {
			r := g.Relations[75]
			r.Members = r.Members[1:]
			g.Relations[75] = r
		}, false},
		{"bridge member", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) {
			w := g.Ways[14]
			w.Tags = map[string]string{"man_made": "bridge"}
			g.Ways[14] = w
		}, false},
		{"wrong way", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) { g.Ways[15] = g.Ways[14] }, false},
		{"open hole", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) { g.Ways[15].Nodes[4] = 8 }, false},
		{"self intersection", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) { g.Ways[15].Nodes[1], g.Ways[15].Nodes[2] = 7, 6 }, false},
		{"outside hole", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) { g.Nodes[6] = osmpbf.Node{ID: 6, Latitude: 7} }, false},
		{"multi outer", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) { g.Relations[75].Members[0].Role = "outer" }, false},
		{"changed tags", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) { g.Relations[75].Tags["bridge"] = "yes" }, false},
		{"different publication", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) { g.Load.ID++ }, false},
		{"dateline", Point{2, 2}, Point{3, 3}, func(g *GroundGeometry) {
			g.Nodes[1] = osmpbf.Node{ID: 1, Latitude: -4, Longitude: -179}
			g.Nodes[2] = osmpbf.Node{ID: 2, Latitude: -4, Longitude: 179}
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := GroundSite{Load: load, Stop: StoppingPosition{At: tc.from}, Target: tc.to}
			g := sampleGeometry(site)
			g.Relations[75].Members[0], g.Relations[75].Members[1] = g.Relations[75].Members[1], g.Relations[75].Members[0]
			s, ok := GroundRelation(load, g.Relations[75])
			if !ok {
				t.Fatal("missing surface")
			}
			g.Ways[14] = osmpbf.Way{ID: 14, Nodes: []int64{1, 2, 3, 4, 1}}
			g.Ways[15] = osmpbf.Way{ID: 15, Nodes: []int64{5, 6, 7, 8, 5}}
			for i, p := range []Point{{-4, -4}, {-4, 4}, {4, 4}, {4, -4}, {-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
				id := int64(i + 1)
				g.Nodes[id] = osmpbf.Node{ID: id, Latitude: p.Latitude, Longitude: p.Longitude}
			}
			if tc.change != nil {
				tc.change(g)
			}
			if got := g.covers(s, site); got != tc.want {
				t.Fatalf("covered %v", got)
			}
		})
	}
}

func TestGroundLinkConcaveWay(t *testing.T) {
	t.Parallel()
	load := AccessLoad{ID: 1, SHA256: testExtract}
	site := GroundSite{Load: load, Stop: StoppingPosition{At: Point{2, 1}}, Target: Point{2, 3}}
	g := sampleGeometry(site)
	w := g.Ways[72]
	w.Nodes = []int64{1, 2, 3, 4, 5, 6, 7, 8, 1}
	g.Ways[72] = w
	for i, p := range []Point{{0, 0}, {0, 4}, {4, 4}, {4, 2.5}, {1, 2.5}, {1, 1.5}, {4, 1.5}, {4, 0}} {
		id := int64(i + 1)
		g.Nodes[id] = osmpbf.Node{ID: id, Latitude: p.Latitude, Longitude: p.Longitude}
	}
	s, ok := GroundWay(load, w)
	if !ok || g.covers(s, site) {
		t.Fatal("link crosses gap")
	}
	g.Ways[72] = osmpbf.Way{ID: 72, Tags: w.Tags, Nodes: []int64{1, 2, 3, 8, 1}}
	if g.covers(s, site) {
		t.Fatal("different ring at same way ID")
	}
	g.Ways[72] = w
	for _, p := range []Point{site.Stop.At, site.Target} {
		site.Stop.At, site.Target = p, p
		if !g.covers(s, site) {
			t.Fatal("endpoint outside")
		}
	}
}
