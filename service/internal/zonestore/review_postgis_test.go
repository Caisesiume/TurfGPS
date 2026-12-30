//go:build postgis

package zonestore

import (
	"math"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestReviewTargetsCurrent(t *testing.T) {
	ctx := t.Context()
	pool := openScratch(t)
	reader, err := NewReader(pool)
	if err != nil {
		t.Fatal(err)
	}

	target := func(z corridor.Zone) planner.MapZone {
		return planner.MapZone{
			ID: z.ID, Name: z.Name,
			Point: planner.Point{Latitude: z.Latitude, Longitude: z.Longitude},
			Stop:  planner.Point{Latitude: 59.32, Longitude: 18.05},
		}
	}
	selected, replacement := target(onRoute), target(nearRoute)
	check := func(label string, want bool, targets ...planner.MapZone) {
		t.Helper()
		got, err := reader.ReviewTargetsCurrent(ctx, targets)
		if err != nil || got != want {
			t.Errorf("%s: got (%v, %v), want (%v, nil)", label, got, err, want)
		}
	}

	loadZones(t, pool, onRoute, nearRoute)
	check("unchanged targets sharing a different stop", true, selected, replacement)
	loadZones(t, pool, offRoute)
	check("unrelated feed addition", true, replacement, selected)

	changed := replacement
	changed.Name += " "
	check("renamed replacement", false, selected, changed)
	check("conflicting snapshots of one ID", false, changed, replacement)
	changed = replacement
	changed.Point.Latitude = math.Nextafter(changed.Point.Latitude, 90)
	check("latitude changed", false, selected, changed)
	changed = replacement
	changed.Point.Longitude = math.Nextafter(changed.Point.Longitude, 180)
	check("longitude changed", false, changed, selected)

	if _, err := pool.Exec(ctx, "DELETE FROM zone WHERE id = $1", selected.ID); err != nil {
		t.Fatal(err)
	}
	check("deleted target on undo", false, replacement, selected)
	check("remaining replacement", true, replacement)

	other := onRoute
	other.ID = onSwappedRoute.ID
	loadZones(t, pool, other)
	check("identical target under another ID", false, selected)
	moved := onRoute
	moved.Latitude = nearRoute.Latitude
	loadZones(t, pool, moved)
	check("original ID restored at a different point", false, replacement, selected)
	check("updated target", true, target(moved), replacement)
}
