package planner

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

type footSource func(context.Context, AccessLoad, []int64) (PedestrianWayBatch, error)

func (f footSource) PedestrianWays(ctx context.Context, l AccessLoad, ids []int64) (PedestrianWayBatch, error) {
	return f(ctx, l, ids)
}

func TestPedestrianPermissions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		tags map[string]string
		want bool
	}{
		{"no tag", nil, true},
		{"foot exception", map[string]string{"access": "no", "foot": "yes"}, true},
		{"private", map[string]string{"access": "private", "foot": "yes"}, false},
		{"customers", map[string]string{"access": "customers", "foot": "designated"}, false},
		{"vehicle permission", map[string]string{"access": "no", "motorcar": "yes"}, false},
		{"vehicle denial", map[string]string{"motor_vehicle": "no", "vehicle": "private", "foot": "designated"}, true},
		{"barred", map[string]string{"access": "yes", "foot": "no"}, false},
		{"no exception", map[string]string{"access": "no"}, false},
		{"foot private", map[string]string{"foot": "private"}, false},
		{"qualified", map[string]string{"foot": "yes", "foot:forward": "no"}, false},
		{"conditional", map[string]string{"foot:conditional": "no @ (wet)"}, false},
		{"negated", map[string]string{"foot": "yes", "not:foot": "yes"}, false},
		{"one way", map[string]string{"oneway:foot": "yes"}, false},
		{"general qualifier", map[string]string{"foot": "yes", "access:backward": "private"}, false},
		{"blank", map[string]string{"foot": ""}, false},
		{"ambiguous", map[string]string{"foot": "yes;private"}, false},
		{"unrecognised", map[string]string{"access": "unknown", "foot": "yes"}, false},
		{"miskeyed", map[string]string{"Foot": "no"}, false},
		{"footway", map[string]string{"footway": "sidewalk"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tags := tc.tags
			if tags == nil {
				tags = map[string]string{}
			}
			tags["highway"] = "path"
			way := pedestrianAccess(osmpbf.Way{ID: 1, Tags: tags})
			if usableWays([]PedestrianWay{way}) != tc.want {
				t.Fatal(way)
			}
		})
	}
}

type footExtract struct{ ways map[int64]osmpbf.Way }

func (*footExtract) Header(osmpbf.Header) error     { return nil }
func (*footExtract) Node(osmpbf.Node) error         { return nil }
func (*footExtract) Relation(osmpbf.Relation) error { return nil }
func (f *footExtract) Way(w osmpbf.Way) error {
	if _, want := f.ways[w.ID]; want {
		f.ways[w.ID] = w
	}
	return nil
}

func TestPedestrianWaysGoteborg(t *testing.T) {
	t.Parallel()
	const a, b, private = 246569602, 976609118, 9000000000000001362
	raw, err := os.Open("../valhalla/testdata/goteborg-inom-vallgraven.osm.pbf")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := raw.Close(); err != nil {
			t.Error(err)
		}
	})
	f := footExtract{map[int64]osmpbf.Way{a: {}, b: {}, private: {}}}
	if err := osmpbf.Read(raw, &f); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{a, b} {
		tags := f.ways[id].Tags
		if tags["access"] != "no" || tags["foot"] != "designated" {
			t.Fatalf("fixture changed: %d %v", id, tags)
		}
	}
	if tags := f.ways[private].Tags; tags["access"] != "private" || tags["foot"] != "yes" {
		t.Fatal(tags)
	}
	load := AccessLoad{ID: 1, SHA256: testExtract}
	calls := 0
	source := footSource(func(_ context.Context, l AccessLoad, ids []int64) (PedestrianWayBatch, error) {
		calls++
		if l != load || (calls == 1 && !slices.Equal(ids, []int64{a, b})) || (calls == 2 && !slices.Equal(ids, []int64{b, private, a})) {
			t.Fatal(l, ids)
		}
		return PedestrianWayBatch{Load: l, Ways: f.ways}, nil
	})
	out, err := (PedestrianPath{Edges: []Edge{{WayID: a}, {WayID: b}, {WayID: a}}}).CheckWays(t.Context(), load, source)
	if err != nil || !usableWays(out) || len(out) != 3 || out[0].WayID != a || out[1].WayID != b || out[2] != out[0] {
		t.Fatalf("outbound %+v %v", out, err)
	}
	back, err := (PedestrianPath{Edges: []Edge{{WayID: b}, {WayID: private}, {WayID: a}}}).CheckWays(t.Context(), load, source)
	if err != nil || len(back) != 3 || !back[1].AccessRestricted || calls != 2 {
		t.Fatalf("return %+v %v", back, err)
	}
	link := AccessConnection{Ways: append(out, back...)}
	if out[0].PlainSurfaceTag != "asphalt" || out[1].PlainSurfaceTag != "" || back[0] != out[1] || back[1].PlainSurfaceTag != "" || back[2] != out[0] {
		t.Fatal("wrong walking surfaces", out, back)
	}
	if link.pedestrianAccess() {
		t.Fatal("private return way admitted")
	}
}

func TestWalkingSurfaceObservations(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value, key, want string
	}{
		{"paving_stones", "", "paving_stones"},
		{"asphalt;gravel", "", ""},
		{"asphalt @ (wet)", "", ""},
		{"asphalt", "surface:conditional", ""},
		{"asphalt", "sidewalk:both:surface", ""},
		{"asphalt", " Surface ", ""},
		{"", "surface:forward", ""},
		{"gravel", "name", "gravel"},
	} {
		tags := map[string]string{"highway": "path", "surface": tc.value}
		if tc.key != "" {
			tags[tc.key] = ""
		}
		w := osmpbf.Way{ID: 1, Tags: tags}
		if got := pedestrianAccess(w); !got.Checked || got.PlainSurfaceTag != tc.want {
			t.Fatal(tags, got)
		}
		tags["access"] = "private"
		if got := pedestrianAccess(w); !got.AccessRestricted {
			t.Fatal(tags, got)
		}
	}
}

func TestPedestrianEvidenceGaps(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"missing", "empty tags", "other way", "republished", "other digest", "failed", "cancel"} {
		t.Run(tc, func(t *testing.T) {
			load := AccessLoad{ID: 7, SHA256: testExtract}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			path := PedestrianPath{Edges: []Edge{{WayID: 1}, {WayID: 2}}}
			unavailable := errors.New("store unavailable")
			source := footSource(func(context.Context, AccessLoad, []int64) (PedestrianWayBatch, error) {
				b := PedestrianWayBatch{Load: load, Ways: map[int64]osmpbf.Way{1: {ID: 1, Tags: map[string]string{"highway": "footway"}}}}
				switch tc {
				case "empty tags":
					b.Ways[2] = osmpbf.Way{ID: 2}
				case "other way":
					b.Ways[2] = b.Ways[1]
				case "republished":
					b.Load.ID++
				case "other digest":
					b.Load.SHA256 += "x"
				case "failed":
					return b, unavailable
				case "cancel":
					cancel()
				}
				return b, nil
			})
			got, err := path.CheckWays(ctx, load, source)
			if tc == "missing" || tc == "empty tags" {
				if err != nil || len(got) != 2 || got[1].Checked || usableWays(got) {
					t.Fatalf("missing evidence %+v %v", got, err)
				}
				return
			}
			want := ErrAccessUnchecked
			if tc == "failed" {
				want = unavailable
			}
			if tc == "cancel" {
				want = context.Canceled
			}
			if got != nil || !errors.Is(err, want) {
				t.Fatalf("partial result %+v %v", got, err)
			}
		})
	}
}
