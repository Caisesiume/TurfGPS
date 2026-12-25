package planner

import (
	"context"
	"errors"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func TestServiceStopCannotTransferToJoiningRoad(t *testing.T) {
	t.Parallel()
	// The sample route drives way 3. Way 42 meets it at the stopping
	// point, but only 42 supplies the feature that supports this stop.
	req, open, evaluate, _ := reportAtServiceWay(t, false, 42)
	req.AdditionalTimeLimit = testLimit(t, "1800")
	p := open()
	source := p.markings.(roadSample)
	lookup := source.lookup
	source.lookup = func(ctx context.Context, l AccessLoad, id int64) (osmpbf.Way, error) {
		w, err := lookup(ctx, l, id)
		if id != 42 {
			w.Tags["stopping"] = "no"
		}
		return w, err
	}
	p.markings = source
	shown := false
	err := p.PresentRecommendations(t.Context(), req, nil, evaluate, func(int32) (float64, error) { return 1, nil }, RecommendationView{
		Show: func(context.Context, []PresentedAlternative, string) error { shown = true; return nil },
	})
	if !errors.Is(err, ErrStopNotOnRoute) || shown {
		t.Fatalf("joined service stop shown=%v, err=%v", shown, err)
	}
}

type serviceSample struct {
	AccessMarkings
	evidence StoppingWayEvidence
}

func (s serviceSample) StoppingWay(_ context.Context, _ AccessLoad, id int64) (StoppingWayEvidence, error) {
	w := s.evidence
	w.ID = id
	return w, nil
}

func TestGenericServiceStop(t *testing.T) {
	t.Parallel()
	_, max := roadFixture(t)
	for _, class := range []AccessClass{AccessDirectRoad, AccessParkAndWalk} {
		for _, tc := range []string{"eligible", "no subtype value", "driveway", "parking rule", "conditional", "restricted", "legacy", "wrong way", "not service", "refused class", "no limit", "missing restriction check", "restricted feature", "independently excluded", "unverified terrain", "separate parking"} {
			t.Run(tc, func(t *testing.T) {
				b, _ := chainFixture(t, 1)
				checks := fixtureChecks(t, map[int32]AccessClass{1: class})
				checks.road = nil
				w := StoppingWayEvidence{Way: osmpbf.Way{Tags: map[string]string{"highway": "service", "maxspeed": max}}, ServiceRestriction: NoRestrictionRecorded}
				f := StopFeature{Kind: MappedServiceRoad, OSMType: "w", OSMID: 42, Restriction: NoRestrictionRecorded}
				switch tc {
				case "no subtype value":
					w.Tags["service"] = ""
				case "driveway":
					w.Tags["service"] = "driveway"
				case "parking rule":
					w.Tags["parking:both"] = "no"
					w.Tags["access"] = "yes"
				case "conditional":
					w.Tags["stopping:conditional"] = "no @ (wet)"
				case "restricted":
					w.ServiceRestriction = RestrictionRecorded
				case "legacy":
					w.ServiceRestriction = 0
				case "wrong way":
					b.road.resolve = func(_ context.Context, p StoppingPosition) (*DrivingStop, error) {
						return &DrivingStop{At: p.At, WayID: 77}, nil
					}
				case "not service":
					w.Tags["highway"] = "residential"
				case "refused class":
					w.Tags["motorroad"] = "yes"
				case "no limit":
					delete(w.Tags, "maxspeed")
				case "missing restriction check":
					f.Restriction = 0
				case "restricted feature":
					f.Restriction = RestrictionRecorded
				case "independently excluded":
					checks.Excluded = func(context.Context, corridor.Zone, StoppingPosition) (bool, error) { return true, nil }
				case "unverified terrain":
					validate := func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
						v := supportedAccess(z, pos, class)
						v.Terrain.KnownBarriers = false
						return v, nil
					}
					checks.Direct = validate
					checks.Walk = singleWalk(validate)
				case "separate parking":
					f.Kind = MappedParking
				}
				b.planner.markings = serviceSample{b.planner.markings, w}
				checks.Identify = func(_ context.Context, z corridor.Zone) (StopFeature, *Point, error) {
					at := shops
					if class == AccessDirectRoad {
						at = Point{Latitude: z.Latitude, Longitude: z.Longitude}
					}
					return f, &at, nil
				}
				got, err := b.ClassifyAccess(t.Context(), checks)
				if err != nil || len(got) != 1 {
					t.Fatalf("classification %v %v", got, err)
				}
				c := got[0].Candidate()
				e, priced := c.Estimate()
				if tc != "eligible" && tc != "separate parking" {
					if priced || c.Class() == AccessDirectRoad || c.Class() == AccessParkAndWalk {
						t.Fatalf("unexpected qualifying stop %+v", c)
					}
					return
				}
				wantNotice := tc == "eligible"
				if wantNotice {
					s := e.Stop()
					if !s.network.reaches(s.At, 1) || s.network.permitsStop(s.At, 1) || !s.network.permitsStop(s.At, 42) {
						t.Fatal("joined connectivity changed the stopping way")
					}
				}
				level := checks.Labels.Supported
				if wantNotice {
					level = checks.Labels.Uncertain
				}
				if !priced || c.Class() != class || e.Confidence() != level || c.Uncertainty().StoppingUnverified != wantNotice || e.Stop().Uncertainty.StoppingUnverified != wantNotice {
					t.Fatalf("service warning or confidence incorrect %+v", c)
				}
			})
		}
	}
}
