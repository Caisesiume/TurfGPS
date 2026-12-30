package planner

import (
	"context"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func prefixFixture(t *testing.T, fault string) (DetourBase, AccessChecks) {
	t.Helper()
	b, checks := discoveryFixture(t, 2)
	at := func(i int) Point { z := b.road.Zones[i]; return Point{Latitude: z.Latitude, Longitude: z.Longitude} }
	near, far := at(0), at(1)
	way := b.road.Route.Legs[0].Edges[0].WayID
	b.planner.routing = walkEngine{b.planner.routing, func(a, d Point) (PedestrianPath, error) {
		id := way
		shape := []Point{a, d}
		if a == far || d == far {
			mid := near
			if fault == "point" {
				mid = northBy(.01)(near)
			}
			shape = []Point{a, mid, d}
			if fault == "way" || fault == "far return" && a == far {
				id++
			}
		}
		if fault == "near return" && a == near {
			id++
		}
		return PedestrianPath{RequestedFrom: a, RequestedTo: d, Edges: []Edge{{WayID: id, Shape: shape}}}, nil
	}}
	store := struct {
		measuredStore
		stoppingWays
	}{stoppingWays: b.planner.markings.(stoppingWays)}
	store.AccessMarkings = b.planner.markings
	store.footSource = func(_ context.Context, l AccessLoad, ids []int64) (PedestrianWayBatch, error) {
		id := ids[0]
		return PedestrianWayBatch{Load: l, Ways: map[int64]osmpbf.Way{id: {ID: id, Tags: map[string]string{"highway": "service"}}}}, nil
	}
	store.distances = func(_ AccessLoad, spans []WalkSpan) ([]float64, error) { return []float64{20, 10}[:len(spans)], nil }
	b.planner.markings = store
	return b, checks.WithWalkTerrain(func(_ context.Context, s GroundSite, spans []WalkSpan) (WalkTerrain, error) {
		e := WalkTerrain{Site: s, Drivable: true, Connected: true, AreasClear: true, Structures: StructuresClear, Barriers: BarriersClear, KnownSurface: true, CompleteProfile: fault != "partial" || s.ZoneID != 2}
		for _, span := range spans {
			e.Samples = append(e.Samples, WalkSample{span, &GroundGrade{s.Load, span, "survey", new(float64), new(float64)}, "paved"})
		}
		return e, nil
	})
}

func TestCheckedPrefixPricing(t *testing.T) {
	b, checks := prefixFixture(t, "")
	none := func(context.Context, corridor.Zone, corridor.Zone) (WalkingLeg, error) { return WalkingLeg{}, nil }
	singles, err := WalkingRecommendations(checks, none, testTimings, nil, false)(t.Context(), b)
	if err != nil || len(singles) != 2 {
		t.Fatalf("individuals %d: %v", len(singles), err)
	}
	got, err := CheckedPrefixRecommendations(checks, testTimings, nil, false)(t.Context(), b)
	if err != nil || len(got) != 1 {
		t.Fatalf("want one checked prefix stop, got %d: %v", len(got), err)
	}
	s := got[0].candidate.estimate.stop
	a, z := singles[0].candidate.estimate.stop, singles[1].candidate.estimate.stop
	if !slices.Equal(s.ZoneIDs(), []int32{1, 2}) || s.Time >= a.Time+z.Time || s.Time != z.Time+takeoverTime(nil, false) || s.walk != z.walk || len(got[0].individuals) != 2 {
		t.Fatal("wrong shared price or fallback", s)
	}

	zones := promotedZones{}
	for _, d := range singles {
		p := d.candidate.estimate.stop.path
		zones[p.site.ZoneID] = MapZone{ID: p.site.ZoneID, Name: "test", Point: p.site.Target}
	}
	view := PresentedAlternative{Stops: []PresentedStop{{Stop: s, mapZones: zones.forStop(s)}}}
	visits, err := view.MapZones()
	if err != nil || len(visits) != 2 {
		t.Fatal(visits, err)
	}
	for i, v := range visits {
		out, back := v.Walk()
		p := singles[i].candidate.estimate.stop.path
		original := got[0].individuals[i].candidate.estimate.stop
		if len(out) != i+2 || !slices.Equal(out, p.outbound) || !slices.Equal(back, p.back) || original.Time != singles[i].candidate.estimate.stop.Time || original.path == nil {
			t.Fatal("lost constituent visit", v, out, back)
		}
	}
}

func TestCheckedPrefixEvidence(t *testing.T) {
	for _, fault := range []string{"way", "point", "near return", "far return", "partial", "limit"} {
		t.Run(fault, func(t *testing.T) {
			b, checks := prefixFixture(t, fault)
			want := 2
			if fault == "limit" {
				b.road.maximumWalk, _ = NewWalkingLimit(25)
			}
			if fault != "way" && fault != "point" {
				want = 1
			}
			got, err := CheckedPrefixRecommendations(checks, testTimings, nil, false)(t.Context(), b)
			if err != nil {
				t.Fatal(err)
			}
			priced := 0
			for _, d := range got {
				if len(d.individuals) > 0 {
					t.Fatal("shared despite missing evidence")
				}
				if _, ok := d.candidate.Estimate(); ok {
					priced++
				}
			}
			if priced != want {
				t.Fatalf("priced %d, want %d", priced, want)
			}
		})
	}
}

func TestCheckedPrefixBinding(t *testing.T) {
	for _, fault := range []string{"visit", "load", "profile", "missing spans", "missing path", "broken geometry", "excluded", "budget", "reversed"} {
		t.Run(fault, func(t *testing.T) {
			b, checks := prefixFixture(t, "")
			ds, err := b.ClassifyAccess(t.Context(), checks)
			if err != nil || len(ds) != 2 {
				t.Fatal(err)
			}
			c := &ds[1].candidate
			s := &c.estimate.stop
			budget := walkOrderBudget
			switch fault {
			case "visit":
				c.routeIndex++
				s.routeVertex = new(c.routeIndex)
			case "load":
				s.path.site.Load.ID++
			case "profile":
				c.outbound[0].Surface = "gravel"
			case "missing spans":
				s.path.retraced = nil
			case "broken geometry":
				s.path.back[1] = shops
			case "missing path":
				s.path = nil
			case "excluded":
				checks.Excluded = func(context.Context, corridor.Zone, StoppingPosition) (bool, error) { return true, nil }
			case "budget":
				budget = 1
			case "reversed":
				slices.Reverse(ds)
			}
			groups, err := b.searchWalks(t.Context(), checks, nil, ds, budget)
			if err != nil {
				t.Fatal(err)
			}
			if fault == "reversed" {
				if len(groups) != 1 || !slices.Equal(groups[0].zones, []int32{1, 2}) {
					t.Fatal("lost prefix in reverse promotion order")
				}
			} else if len(groups) != 2 {
				t.Fatal("expected separate walks", groups)
			}
		})
	}
}
