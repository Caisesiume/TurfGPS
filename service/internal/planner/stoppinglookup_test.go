package planner

import (
	"context"
	"errors"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

type roadSample struct {
	AccessMarkings
	lookup func(context.Context, AccessLoad, int64) (osmpbf.Way, error)
}

func (s roadSample) StoppingWay(ctx context.Context, load AccessLoad, id int64) (osmpbf.Way, error) {
	return s.lookup(ctx, load, id)
}

type changedPublication struct {
	roadSample
	current AccessLoad
}

func (s *changedPublication) CurrentLoad(context.Context) (AccessLoad, error) { return s.current, nil }

func TestPublishedRoadRequiresCurrentStore(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 2)
	checks.road = nil
	if got, err := b.ClassifyAccess(t.Context(), checks); got != nil || !errors.Is(err, ErrAccessUnchecked) {
		t.Fatalf("no reader: %v, %v", got, err)
	}
	_, max := roadFixture(t)
	source := &changedPublication{current: b.load}
	source.AccessMarkings = b.planner.markings
	source.lookup = func(_ context.Context, load AccessLoad, id int64) (osmpbf.Way, error) {
		source.current.ID = load.ID + 1
		return osmpbf.Way{ID: id, Tags: map[string]string{"highway": "service", "maxspeed": max}}, nil
	}
	b.planner.markings = source
	if got, err := b.ClassifyAccess(t.Context(), checks); got != nil || !errors.Is(err, ErrExtractMismatch) {
		t.Fatalf("publication changed: %v, %v", got, err)
	}
}

func TestPublishedReplacementRoad(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 1)
	_, max := roadFixture(t)
	b.road.resolve = fixtureDrive
	checks.Identify = func(_ context.Context, z corridor.Zone) (StopFeature, *Point, error) {
		return StopFeature{Kind: MappedLayBy, OSMType: "n", OSMID: 1, Restriction: NoRestrictionRecorded}, &Point{Latitude: z.Latitude, Longitude: z.Longitude}, nil
	}
	checks.WalkingPosition = func(_ context.Context, _ corridor.Zone, _ StoppingPosition) (StopFeature, *Point, error) {
		at := shops
		return StopFeature{Kind: MappedParking, OSMType: "w", OSMID: 2, Restriction: NoRestrictionRecorded}, &at, nil
	}
	b.planner.markings = roadSample{b.planner.markings, func(_ context.Context, load AccessLoad, id int64) (osmpbf.Way, error) {
		if load != b.load {
			t.Fatal("wrong publication")
		}
		class := "trunk_link"
		if id == 2 {
			class = "service"
		}
		return osmpbf.Way{ID: id, Tags: map[string]string{"highway": class, "maxspeed": max}}, nil
	}}
	got, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil || len(got) != 1 {
		t.Fatalf("replacement: %+v %v", got, err)
	}
	c := got[0].Candidate()
	pos, ok := c.Position()
	if !ok || pos.DrivingWayID != 2 || c.Class() != AccessParkAndWalk {
		t.Fatalf("replacement not checked: %+v", pos)
	}
}

func TestPublishedRoadBeforePricing(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"ramp", "missing", "wrong ID", "error", "accepted"} {
		t.Run(tc, func(t *testing.T) {
			b, checks := chainFixture(t, 2)
			_, max := roadFixture(t)
			calls := map[int64]int{}
			contexts := 0
			checks.Manoeuvre = func(_ context.Context, pos StoppingPosition) (Manoeuvre, error) {
				if pos.DrivingWayID != 42 || tc != "accepted" {
					t.Fatal("timing for a refused or joining road")
				}
				contexts++
				return ParkingOrRest, nil
			}
			price := checks.BasePrice
			checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
				if road.WayID != 42 || road.Manoeuvre != ParkingOrRest || road.EstablishedLimitKPH != max {
					t.Fatalf("unbound timing %+v", road)
				}
				return price(ctx, z, pos, road, class)
			}
			failed := errors.New("read error")
			b.planner.markings = roadSample{b.planner.markings, func(_ context.Context, load AccessLoad, id int64) (osmpbf.Way, error) {
				calls[id]++
				if load != b.load || (id != 42 && (id < 1 || id > 4)) {
					t.Fatalf("lookup load %+v way %d", load, id)
				}
				w := osmpbf.Way{ID: id, Tags: map[string]string{"highway": "service", "maxspeed": max}}
				if id == 2 {
					w.Tags["highway"] = "trunk_link"
				}
				switch tc {
				case "ramp":
					w.Tags["highway"] = "trunk_link"
				case "missing":
					w.Tags = nil
				case "wrong ID":
					w.ID++
				case "error":
					return osmpbf.Way{}, failed
				}
				return w, nil
			}}
			for pass := 1; pass <= 2; pass++ {
				got, err := b.ClassifyAccess(t.Context(), checks)
				if calls[42] != pass {
					t.Fatalf("wanted one lookup per way per evaluation, got %v after %d", calls, pass)
				}
				if tc == "accepted" {
					if contexts != 2*pass {
						t.Fatal("timing context cached across positions")
					}
					for id := int64(1); id <= 4; id++ {
						if calls[id] != pass {
							t.Fatalf("joined ways %v", calls)
						}
					}
				}
				if tc == "error" || tc == "wrong ID" {
					if err == nil || got != nil || tc == "error" && !errors.Is(err, failed) {
						t.Fatalf("partial result %+v %v", got, err)
					}
					continue
				}
				if err != nil || len(got) != 2 {
					t.Fatalf("candidates %d, err %v", len(got), err)
				}
				for _, candidate := range got {
					c := candidate.Candidate()
					estimate, priced := c.Estimate()
					if priced != (tc == "accepted") {
						t.Fatalf("%s priced %v", tc, priced)
					}
					if priced {
						s := estimate.Stop()
						if s.network.permitsStop(s.At, 2) || !s.network.permitsStop(s.At, 1) {
							t.Fatal("incorrect junction verdict")
						}
					}
				}
			}
		})
	}
}
