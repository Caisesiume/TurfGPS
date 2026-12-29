//go:build valhalla

package accessstore_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/accessstore"
	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Simulate a new publication of identical tiles without changing PostGIS.
type parkingPublication struct {
	*accessstore.Store
	republished bool
}

func (s *parkingPublication) CurrentLoad(ctx context.Context) (planner.AccessLoad, error) {
	load, err := s.Store.CurrentLoad(ctx)
	if s.republished {
		load.ID++
	}
	return load, err
}

// #276. Only the second parking node belongs to a marked site.
// Neither node is a driving barrier.
func TestSharedParkingNodeOffer(t *testing.T) {
	fx := setUp(t) // loads the same extract used for the routing tiles
	load, err := fx.store.CurrentLoad(t.Context())
	if err != nil || load.SHA256 != fx.tiles {
		t.Fatalf("current load %+v does not match tiles %s (%v)", load, fx.tiles, err)
	}
	const base = syntheticBase + 276000
	site := premise(t, fx.opl.relations, "relation", base+15, map[string]string{
		"type": "site", "site": "parking", "access": "customers",
	})
	if !slices.Equal(site.members, []member{{kind: 'n', ref: base + 114}}) {
		t.Fatalf("expected only the second parking node with empty role, got %+v", site.members)
	}
	for _, tc := range []struct {
		name       string
		way, node  int64
		start, end float64
		offer      planner.StopOffer
	}{
		{"open", base + 11, base + 112, 11.756, 11.757, planner.OfferEligible},
		{"customers site", base + 12, base + 114, 11.766, 11.767, planner.OfferWithheld},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			way, node := tc.way, tc.node
			fx.on(t, way, node-1, node)
			fx.isolated(t, way)
			w := premise(t, fx.opl.ways, "way", way, map[string]string{"highway": "service", "maxspeed": "5"})
			start := premise(t, fx.opl.nodes, "node", node-1, nil)
			end := premise(t, fx.opl.nodes, "node", node, map[string]string{"amenity": "parking"})
			if len(w.tags) != 2 || len(start.tags) != 0 || len(end.tags) != 1 ||
				start.lat != 57.225 || start.lon != tc.start || end.lat != 57.225 || end.lon != tc.end {
				t.Fatalf("unexpected parking segment: %+v from %+v to %+v", w, start, end)
			}
			// The other vertex is about 60 m away, outside offerPlanner's 2 m cap.
			from := planner.Point{Latitude: start.lat, Longitude: start.lon}
			at := planner.Point{Latitude: end.lat, Longitude: end.lon}
			want := planner.StoppingPosition{At: at, DrivingWayID: way, Feature: planner.StopFeature{
				Kind: planner.MappedParking, OSMType: "n", OSMID: node, Restriction: planner.NoRestrictionRecorded, SiteChecked: true,
			}}
			car, err := fx.routing.ResolveDrivingStop(ctx, want)
			if err != nil || car == nil || car.At != at || car.WayID != way {
				t.Fatalf("expected exact car correlation for %+v, got %+v (%v)", want, car, err)
			}
			marked := tc.offer == planner.OfferWithheld
			named, err := fx.store.ParkingSite(ctx, load, "n", node)
			if err != nil || named != marked {
				t.Fatalf("node %d marked site membership = %v, want %v (%v)", node, named, marked, err)
			}
			evidence, err := fx.store.StoppingWay(ctx, load, way)
			expected := planner.ParkingNode{ID: node, At: at, Restriction: planner.NoRestrictionRecorded, SiteChecked: true, NamedByMarkedSite: marked}
			road := planner.StoppingRoadFromWay(evidence.Way, 0)
			if err != nil || road.WayID != way || !road.ClassAdmitted || road.EstablishedLimitKPH != "5" ||
				!evidence.LevelTagsComplete || evidence.ServiceRestriction != planner.NoRestrictionRecorded ||
				!slices.Equal(evidence.ParkingNodes, []planner.ParkingNode{expected}) {
				t.Fatalf("expected open road and %+v, got %+v (%v)", expected, evidence, err)
			}
			if hits := fx.offerArrival(t, from, want); len(hits) != 0 {
				t.Fatalf("site changed the driving approach: %v", hits)
			}
			store := &parkingPublication{Store: fx.store}
			p, limit := fx.offerPlanner(t, store)
			// A standalone caller claiming clear membership cannot override the store.
			checkStopOffer(t, p, from, want, tc.offer)
			req := planner.Request{Origin: from, Destination: at, AdditionalTimeLimit: limit}
			checks := planner.AccessChecks{
				Labels: planner.ConfidenceLabels{Supported: "supported", Uncertain: "review"},
				Excluded: func(_ context.Context, _ corridor.Zone, pos planner.StoppingPosition) (bool, error) {
					if marked || pos != want {
						t.Fatalf("parking identity changed around car correlation: %+v", pos)
					}
					return false, nil
				},
				BasePrice: func(_ context.Context, z corridor.Zone, pos planner.StoppingPosition, road planner.StoppingRoad, class planner.AccessClass) (planner.Stop, error) {
					if marked || pos != want || road.WayID != way || class != planner.AccessDirectRoad {
						t.Fatalf("unexpected pricing on way %d: %+v, class %v", road.WayID, pos, class)
					}
					return planner.Stop{Zone: z.ID, At: pos.At, Time: time.Minute}, nil
				},
			}
			ground := func(_ context.Context, site planner.GroundSite) (planner.GroundEvidence, error) {
				if marked || site.ZoneID != 1 || site.Load != load || site.Stop != want || site.Target != at {
					t.Fatalf("ground check drifted: %+v", site)
				}
				return parkingNodeGround(site), nil
			}
			checks = checks.WithRouteServiceStops(ground)
			reserveChecks := checks.WithRouteServiceStops(func(ctx context.Context, site planner.GroundSite) (planner.GroundEvidence, error) {
				e, err := ground(ctx, site)
				e.KnownSurface = false
				return e, err
			})
			reserveChecks.BasePrice = func(context.Context, corridor.Zone, planner.StoppingPosition, planner.StoppingRoad, planner.AccessClass) (planner.Stop, error) {
				t.Fatal("reserve reached pricing")
				return planner.Stop{}, nil
			}
			checkRoute := func(legs []planner.Leg) {
				t.Helper()
				if len(legs) != 1 || legs[0].Warned || !slices.Equal(slices.Compact(wayIDs(legs[0].Edges)), []int64{way}) ||
					!slices.Equal(slices.Compact(slices.Clone(legs[0].Shape)), []planner.Point{from, at}) {
					t.Fatalf("expected checked route to parking node on %d, got %+v", way, legs)
				}
			}
			evaluated := false
			evaluate := func(ctx context.Context, b planner.DetourBase) ([]planner.DetourCandidate, error) {
				checkRoute(b.Promotion().Route.Legs)
				cs, err := b.ClassifyAccess(ctx, checks)
				if err != nil || len(cs) != 1 {
					t.Fatalf("expected one classification, got %d (%v)", len(cs), err)
				}
				if pos, priced := cs[0].Candidate().Position(); priced == marked || priced && pos != want {
					t.Fatalf("unexpected parking selection %+v, priced=%v", pos, priced)
				}
				reserves, err := b.ClassifyAccess(ctx, reserveChecks)
				if err != nil || len(reserves) != 1 {
					t.Fatalf("expected one reserve classification, got %d (%v)", len(reserves), err)
				}
				r := reserves[0].Candidate()
				if _, priced := r.Estimate(); priced || r.Class() != planner.AccessUncertain {
					t.Fatalf("reserve class=%v, priced=%v", r.Class(), priced)
				}
				if label, assessed := r.Confidence(); assessed == marked || assessed && label != "review" {
					t.Fatalf("unexpected reserve assessment %q, assessed=%v", label, assessed)
				}
				for _, pick := range []struct {
					c   planner.DetourCandidate
					use planner.ReviewUse
				}{
					{cs[0], planner.ReviewReplacement},
					{reserves[0], planner.ReviewReserve},
				} {
					got, err := b.CheckReviewAccess(ctx, pick.c, pick.use)
					if err != nil || got != tc.offer {
						t.Fatalf("review use %v: got %v (%v), want %v", pick.use, got, err, tc.offer)
					}
					if !marked {
						store.republished = true
						got, err = b.CheckReviewAccess(ctx, pick.c, pick.use)
						store.republished = false
						if got != planner.OfferWithheld || !errors.Is(err, planner.ErrExtractMismatch) {
							t.Fatalf("stale review use %v: got %v (%v)", pick.use, got, err)
						}
					}
				}
				evaluated = true
				return cs, nil
			}
			if marked {
				expectDriveOnly(t, p, req, evaluate)
				if !evaluated {
					t.Fatal("marked parking case skipped discovery")
				}
				return
			}
			shown := false
			view := planner.RecommendationView{Show: func(_ context.Context, offers []planner.PresentedAlternative, _ string) error {
				for _, offer := range offers {
					for _, stop := range offer.Stops {
						checkRoute(offer.Journey.Legs)
						if len(offer.Stops) != 1 || stop.Zone != 1 || stop.At != at || !slices.Equal(stop.AccessNotices, []string{"We’re unsure whether you can stop here."}) {
							t.Fatalf("wrong stop or missing uncertainty notice: %+v", stop)
						}
						shown = true
					}
				}
				return nil
			}}
			if err := p.PresentRecommendations(ctx, req, nil, evaluate, func(int32) (float64, error) { return 1, nil }, view); err != nil || !shown {
				t.Fatalf("parking stop shown=%v (%v)", shown, err)
			}
		})
	}
}

// Synthetic direct-access evidence, identical for both site variants.
func parkingNodeGround(site planner.GroundSite) planner.GroundEvidence {
	w := osmpbf.Way{ID: 72, Nodes: []int64{1, 2, 3, 1}, Tags: map[string]string{"area:highway": "service"}}
	surface, _ := planner.GroundWay(site.Load, w)
	g := &planner.GroundGeometry{Load: site.Load, Ways: map[int64]osmpbf.Way{w.ID: w}, Nodes: map[int64]osmpbf.Node{
		1: {ID: 1, Latitude: 57.2249, Longitude: site.Target.Longitude - 0.0001},
		2: {ID: 2, Latitude: 57.2249, Longitude: site.Target.Longitude + 0.0001},
		3: {ID: 3, Latitude: 57.2251, Longitude: site.Target.Longitude},
	}}
	return planner.GroundEvidence{Site: site, Drivable: true, KnownSurface: true, Surface: surface, Geometry: g,
		Structures: planner.StructuresClear, Barriers: planner.BarriersClear, ConflictsClear: true,
		CompatibleTerrain: true, CompleteProfile: true}
}
