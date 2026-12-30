//go:build valhalla

package accessstore_test

import (
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// #300 AC13–17. Containment alone establishes neither a stop nor a legal turn.
func TestSurfaceParkingFootprint(t *testing.T) {
	fx := setUp(t)
	const id = 183574746
	way := premise(t, fx.opl.ways, "way", id, map[string]string{
		"amenity": "parking", "parking": "surface", "access": "yes",
	})
	if len(way.tags) != 3 || marked(way.tags) {
		t.Fatalf("expected unrestricted surface parking on way %d, got %v", id, way.tags)
	}
	for rel, r := range fx.opl.relations {
		for _, m := range r.members {
			if m.kind == 'w' && m.ref == id {
				t.Fatalf("expected standalone way %d, found in relation %d", id, rel)
			}
		}
	}

	fx.on(t, id, 1939789317, 1939789308, 1939789298, 1939789302, 1939789317)
	at := planner.Point{Longitude: 11.972309, Latitude: 57.704154}
	// The point lies strictly to the right of each clockwise edge of this
	// quadrilateral. Check against OPL coordinates independently of PostGIS.
	a := premise(t, fx.opl.nodes, "node", way.nodes[0], nil)
	for _, ref := range way.nodes[1:] {
		b := premise(t, fx.opl.nodes, "node", ref, nil)
		cross := (b.lon-a.lon)*(at.Latitude-a.lat) - (b.lat-a.lat)*(at.Longitude-a.lon)
		if !(cross < 0) {
			t.Fatalf("point %+v is not strictly inside way %d at edge ending at %d", at, id, ref)
		}
		a = b
	}

	ctx := t.Context()
	load, err := fx.store.CurrentLoad(ctx)
	if err != nil || load.SHA256 != fx.tiles {
		t.Fatalf("current load %+v does not match tiles %s (%v)", load, fx.tiles, err)
	}
	got, err := fx.store.ParkingFootprints(ctx, load, at, nil)
	if err != nil || len(got) != 1 || got[0].OSMType != "w" || got[0].OSMID != id || len(got[0].Parts) != 0 {
		t.Fatalf("expected only way %d with no traversal parts, got %+v (%v)", id, got, err)
	}
}
