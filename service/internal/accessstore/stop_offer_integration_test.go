//go:build valhalla

package accessstore_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/accessstore"
	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// One synthetic zone at the actual last vertex of the admitted run.
type spurZones struct{ heldCopy }

func (spurZones) ZonesInCorridor(_ context.Context, shape []corridor.Point, _ float64) ([]corridor.Zone, error) {
	end := shape[len(shape)-1]
	return []corridor.Zone{{ID: 1, Latitude: end.Latitude, Longitude: end.Longitude}}, nil
}

// Observe the actual lookup during discovery without changing the evidence.
type spurEvidence struct {
	*accessstore.Store
	way  int64
	read bool
}

func (s *spurEvidence) StoppingWay(ctx context.Context, load planner.AccessLoad, id int64) (planner.StoppingWayEvidence, error) {
	w, err := s.Store.StoppingWay(ctx, load, id)
	if err != nil || id != s.way {
		return w, err
	}
	road := planner.StoppingRoadFromWay(w.Way, 0)
	if w.Tags["highway"] != "service" || w.Tags["access"] != "customers" || w.ServiceRestriction != planner.RestrictionRecorded ||
		!road.ClassAdmitted || road.EstablishedLimitKPH != "5" {
		return w, errors.New("expected a published customers-only service road meeting the test speed limit")
	}
	s.read = true
	return w, nil
}

func (fx *fixture) offerPlanner(t *testing.T, store planner.AccessMarkings) (*planner.Planner, planner.TimeLimit) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	spec, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	must(err)
	policy, err := planner.ParseStoppingRoadPolicy("5", "test", string(spec))
	must(err)
	direct, err := planner.ParseDirectTolerance("0", "test")
	must(err)
	width, err := planner.ParseCorridor("1", "2", "1", "test")
	must(err)
	ceiling, err := planner.ParseCeilingMultiplier("1", "test")
	must(err)
	limit, err := planner.ParseTimeLimit("120")
	must(err)

	p, err := planner.New(fx.routing, spurZones{}, store, tilesFrom(fx.tiles),
		planner.AvoidUpTo(testAvoidance), planner.EndsWithin(1), planner.WithPromotionCap(1, "test"),
		planner.WithStoppingRoadPolicy(policy), planner.WithDirectTolerance(direct),
		planner.WithCorridor(width), planner.WithCeilingMultiplier(ceiling))
	must(err)
	return p, limit
}

func expectDriveOnly(t *testing.T, p *planner.Planner, req planner.Request, evaluate planner.EvaluatePromoted) {
	t.Helper()
	shown := false
	view := planner.RecommendationView{Show: func(_ context.Context, offers []planner.PresentedAlternative, _ string) error {
		if len(offers) != 1 || len(offers[0].Stops) != 0 {
			t.Fatal("expected only the drive without a Turf stop")
		}
		shown = true
		return nil
	}}
	if err := p.PresentRecommendations(t.Context(), req, nil, evaluate, func(int32) (float64, error) {
		return 0, errors.New("restricted stop reached scoring")
	}, view); err != nil {
		t.Fatal(err)
	}
	if !shown {
		t.Fatal("expected display")
	}
}

// #276 FR-138. Reaching the user's destination along an admitted run
// does not make the same service road available for a system capture.
func TestMarkedServiceRunNotRecommended(t *testing.T) {
	fx := setUp(t)
	const layout = syntheticBase + 276000
	first, last := layout+5, layout+6
	for _, id := range []int64{first, last} {
		ft := premise(t, fx.opl.ways, "way", id, map[string]string{
			"highway": "service", "access": "customers", "note": "synthetic, not from OpenStreetMap: TurfGPS #276 test case",
		})
		onlyKeys(t, "way", id, ft, "access")
	}
	premise(t, fx.opl.ways, "way", last, map[string]string{"maxspeed": "5"})
	fx.on(t, first, layout+103, layout+107)
	fx.on(t, last, layout+107, layout+108)
	fx.isolated(t, layout+1, layout+2, layout+3, layout+4, first, last)
	store := &spurEvidence{Store: fx.store, way: last}
	p, limit := fx.offerPlanner(t, store)
	req := planner.Request{
		Origin:              planner.Point{Latitude: 57.224, Longitude: 11.7305},
		Destination:         planner.Point{Latitude: 57.225, Longitude: 11.7366},
		AdditionalTimeLimit: limit,
	}
	service := planner.StoppingPosition{At: req.Destination, DrivingWayID: last,
		Feature: planner.StopFeature{Kind: planner.MappedServiceRoad, OSMType: "w", OSMID: last, Restriction: planner.RestrictionRecorded}}
	checkStopOffer(t, p, req.Origin, service, planner.OfferWithheld)
	checks := planner.AccessChecks{
		Excluded: func(context.Context, corridor.Zone, planner.StoppingPosition) (bool, error) {
			return false, errors.New("restricted road passed service discovery")
		},
		BasePrice: func(context.Context, corridor.Zone, planner.StoppingPosition, planner.StoppingRoad, planner.AccessClass) (planner.Stop, error) {
			return planner.Stop{}, errors.New("restricted road reached pricing")
		},
	}.WithRouteServiceStops(nil)
	evaluate := func(ctx context.Context, b planner.DetourBase) ([]planner.DetourCandidate, error) {
		road := b.Promotion()
		if len(road.Zones) != 1 || len(road.Route.Legs) != 1 {
			t.Fatal("expected one promoted zone on the run")
		}
		leg := road.Route.Legs[0]
		if leg.Warned || !slices.Equal(slices.Compact(wayIDs(leg.Edges)), []int64{layout + 1, layout + 2, first, last}) {
			t.Fatalf("expected the unwarned run to the entered destination, got %v", wayIDs(leg.Edges))
		}
		candidates, err := b.ClassifyAccess(ctx, checks)
		if err == nil && (len(candidates) != 1 || !store.read) {
			t.Fatal("classification missed the marked service way")
		}
		return candidates, err
	}
	expectDriveOnly(t, p, req, evaluate)
}

func TestStopOfferPlacementOnlyUnpriced(t *testing.T) {
	fx := setUp(t)
	fx.warnedCases(t)
	p, limit := fx.offerPlanner(t, fx.store)
	from := planner.Point{Latitude: 57.244, Longitude: 11.701}
	pos := offerPoint(planner.Point{Latitude: 57.244, Longitude: 11.705}, synWay(walledCase, 3))
	pos.Feature.Restriction = planner.RestrictionRecorded
	checkStopOffer(t, p, from, pos, planner.OfferPlacementOnly)
	req := planner.Request{Origin: from, Destination: pos.At, AdditionalTimeLimit: limit}
	checks := planner.AccessChecks{
		Identify: func(_ context.Context, z corridor.Zone) (planner.StopFeature, *planner.Point, error) {
			if z.Latitude != pos.At.Latitude || z.Longitude != pos.At.Longitude {
				t.Fatal("expected zone at the placement point")
			}
			return pos.Feature, &pos.At, nil
		},
		WalkingPosition: func(context.Context, corridor.Zone, planner.StoppingPosition) (planner.StopFeature, *planner.Point, error) {
			return planner.StopFeature{}, nil, errors.New("unexpected fallback for restricted parking")
		},
		Excluded: func(context.Context, corridor.Zone, planner.StoppingPosition) (bool, error) { return false, nil },
		BasePrice: func(context.Context, corridor.Zone, planner.StoppingPosition, planner.StoppingRoad, planner.AccessClass) (planner.Stop, error) {
			return planner.Stop{}, errors.New("placement-only point reached pricing")
		},
	}
	expectDriveOnly(t, p, req, func(ctx context.Context, b planner.DetourBase) ([]planner.DetourCandidate, error) {
		candidates, err := b.ClassifyAccess(ctx, checks)
		if err != nil {
			return nil, err
		}
		if len(candidates) != 1 || !candidates[0].Candidate().Restricted() {
			t.Fatal("expected one restricted candidate")
		}
		if _, priced := candidates[0].Candidate().Estimate(); priced {
			t.Fatal("placement-only point received an estimate")
		}
		return candidates, nil
	})
}

// #276 tests the decision shared by system picks. #303 supplies the
// feature and site lookup separately. Point features here are synthetic
// inputs, never assertions that the extract contains parking at the node.
// Routing, way IDs, barriers and area crossings come from the extract.
func offerPoint(at planner.Point, way int64) planner.StoppingPosition {
	return planner.StoppingPosition{At: at, DrivingWayID: way, Feature: planner.StopFeature{
		Kind: planner.MappedParking, OSMType: "n", OSMID: syntheticBase + 276001,
		Restriction: planner.NoRestrictionRecorded, SiteChecked: true,
	}}
}

func checkStopOffer(t *testing.T, p *planner.Planner, from planner.Point, pos planner.StoppingPosition, want planner.StopOffer) {
	t.Helper()
	got, err := p.SelectStopOffer(t.Context(), from, pos)
	checkOfferDecision(t, pos, got, err, want)
}

// Each fixture has one required leg and a single connection. Keep its
// checked base for all picks, inspecting the promotion only for premises.
func (fx *fixture) warnedOfferBase(t *testing.T, from, to planner.Point) planner.DetourBase {
	t.Helper()
	p, limit := fx.offerPlanner(t, fx.store)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	bases, err := p.DetourBases(ctx, planner.Request{Origin: from, Destination: to, AdditionalTimeLimit: limit}, nil)
	if err != nil || len(bases) != 1 {
		t.Fatalf("expected one checked base, got %d (%v)", len(bases), err)
	}
	legs := bases[0].Promotion().Route.Legs
	if len(legs) != 1 {
		t.Fatalf("expected one leg, got %d", len(legs))
	}
	fx.namesEveryMarking(t, legs[0])
	return bases[0]
}

func checkWarnedOffer(t *testing.T, base planner.DetourBase, pos planner.StoppingPosition, want planner.StopOffer) {
	t.Helper()
	got, err := base.SelectStopOffer(t.Context(), 0, pos)
	checkOfferDecision(t, pos, got, err, want)
}

func checkOfferDecision(t *testing.T, pos planner.StoppingPosition, got planner.StopOffer, err error, want planner.StopOffer) {
	t.Helper()
	if err != nil || got != want {
		t.Fatalf("offer at %+v: got %v, %v, want %v", pos, got, err, want)
	}
	err = got.Accept()
	switch want {
	case planner.OfferEligible:
		if err != nil {
			t.Fatal(err)
		}
	case planner.OfferPlacementOnly:
		if !errors.Is(err, planner.ErrPlacementRequired) {
			t.Fatalf("zone acceptance must require separate placement, got %v", err)
		}
	case planner.OfferWithheld:
		if err == nil || errors.Is(err, planner.ErrPlacementRequired) {
			t.Fatalf("withheld pick became an option: %v", err)
		}
	}
}

// Prove that a negative decision isn't just a failed car correlation.
func (fx *fixture) offerArrival(t *testing.T, from planner.Point, pos planner.StoppingPosition) []planner.Crossing {
	t.Helper()
	route, err := fx.routing.Route(t.Context(), from, pos.At, nil)
	if err != nil || len(route.Edges) == 0 {
		t.Fatalf("no driving approach: %v", err)
	}
	last := route.Edges[len(route.Edges)-1]
	if last.WayID != pos.DrivingWayID || len(last.Shape) == 0 || last.Shape[len(last.Shape)-1] != pos.At {
		t.Fatalf("expected exact approach to %v on %d, got %+v", pos.At, pos.DrivingWayID, last)
	}
	hits, err := fx.store.Crossings(t.Context(), route.Edges)
	if err != nil {
		t.Fatal(err)
	}
	return hits
}

func TestStopOfferGatePrivateRoadAndClearApproach(t *testing.T) {
	fx := setUp(t)
	p, _ := fx.avoiding(t)
	// #248 case 32 has an isolated private spur and no bypass of the
	// residents' gate. Approach both from the unmarked road between them.
	fx.warnedCases(t)
	way := func(k int) int64 { return synWay(walledCase, k) }
	node := func(k int) int64 { return synNode(walledCase, k) }
	fx.on(t, way(1), node(1), node(2))
	fx.on(t, way(2), node(3), node(1))
	fx.on(t, way(3), node(1), node(4))
	fx.on(t, way(4), node(4), node(5), node(6))
	fx.on(t, way(5), node(6), node(7))
	from := planner.Point{Latitude: 57.244, Longitude: 11.701}
	clear := offerPoint(planner.Point{Latitude: 57.244, Longitude: 11.705}, way(3))
	if hits := fx.offerArrival(t, from, clear); len(hits) != 0 {
		t.Fatalf("expected clear connection, got %v", hits)
	}
	checkStopOffer(t, p, from, clear, planner.OfferEligible)
	for _, test := range []struct {
		name string
		pos  planner.StoppingPosition
		kind string
		id   int64
	}{
		{"gate", offerPoint(planner.Point{Latitude: 57.244, Longitude: 11.710}, way(5)), "barrier", node(5)},
		{"private road", offerPoint(planner.Point{Latitude: 57.245, Longitude: 11.703}, way(1)), "way", way(1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			hits := fx.offerArrival(t, from, test.pos)
			if !slices.ContainsFunc(hits, func(c planner.Crossing) bool { return c.Kind == test.kind && c.OSMID == test.id }) {
				t.Fatalf("missing required crossing: %v", hits)
			}
			checkStopOffer(t, p, from, test.pos, planner.OfferWithheld)
			restricted := test.pos
			restricted.Feature.Restriction = planner.RestrictionRecorded
			checkStopOffer(t, p, from, restricted, planner.OfferWithheld)
		})
	}
	// A parking point's own restriction alone permits separate placement.
	restricted := clear
	restricted.Feature.Restriction = planner.RestrictionRecorded
	checkStopOffer(t, p, from, restricted, planner.OfferPlacementOnly)
	for _, pos := range []planner.StoppingPosition{clear, restricted} {
		pos.Feature.NamedByMarkedSite = true
		checkStopOffer(t, p, from, pos, planner.OfferWithheld)
	}
	// Driver placement is an independent action. The point isn't a barrier.
	finish := planner.Point{Latitude: 57.244, Longitude: 11.7005}
	j := fx.planned(t, planner.Request{Origin: from, PlacedStops: []planner.PlacedStop{{At: clear.At, AccessConfirmedAt: &clear.At}},
		Destination: finish})
	if len(j.Legs) != 2 || !j.LocationEnd(1).UserStop || j.Legs[0].Warned || j.Legs[1].Warned || !slices.Equal(j.Locations, []planner.Point{from, clear.At, finish}) {
		t.Fatal("expected separate confirmed placement on the public road")
	}
}

func TestStopOfferOwnParkingVersusEnclosingArea(t *testing.T) {
	fx := setUp(t)
	ac := ac1Area
	fx.areaPremise(t, ac, true)
	kind, id := ac.feature()
	park := premise(t, fx.opl.ways, "way", id, map[string]string{"amenity": "parking", "access": "customers"})
	pos := offerPoint(planner.Point{Latitude: 56.8, Longitude: 11.70375}, ac.inside())
	if !fx.ring(t, park.nodes).holds(pos.At.Longitude, pos.At.Latitude) {
		t.Fatal("position outside parking")
	}
	hits := fx.offerArrival(t, ac.from(), pos)
	if len(hits) == 0 || slices.ContainsFunc(hits, func(c planner.Crossing) bool { return c.Kind != "area" || c.OSMType != kind || c.OSMID != id }) {
		t.Fatalf("missing enclosing area: %v", hits)
	}
	p, _ := fx.avoiding(t)
	// An unrelated parking point inside this polygon gets no exemption.
	checkStopOffer(t, p, ac.from(), pos, planner.OfferWithheld)
	pos.Feature.OSMType, pos.Feature.OSMID = kind, id
	pos.Feature.Restriction = planner.RestrictionRecorded
	checkStopOffer(t, p, ac.from(), pos, planner.OfferPlacementOnly)
	refusedStop(t, p, planner.LegEnd{At: ac.from(), EnteredByUser: true}, planner.LegEnd{At: pos.At})
	pos.Feature.NamedByMarkedSite = true
	checkStopOffer(t, p, ac.from(), pos, planner.OfferWithheld)
	// The same position remains available for an explicit, confirmed visit.
	finish := planner.Point{Latitude: 56.8, Longitude: 11.7015}
	j := fx.planned(t, planner.Request{Origin: ac.from(), PlacedStops: []planner.PlacedStop{{At: pos.At, AccessConfirmedAt: &pos.At}}, Destination: finish})
	if len(j.Legs) != 2 || !j.LocationEnd(1).UserStop || !slices.Equal(j.Locations, []planner.Point{ac.from(), pos.At, finish}) {
		t.Fatal("confirmed parking visit was lost")
	}
}

// #300 supplies the admitted leg. Use #271's actual no-stop journey
// through the gate to the private spur, including its recorded stretches.
func TestStopOfferWarnedVisitOnPrivateRoad(t *testing.T) {
	fx := setUp(t)
	tc := fx.warnedCases(t)[3]
	base := fx.warnedOfferBase(t, tc.req.Origin, tc.req.Intermediates[0])
	leg := base.Promotion().Route.Legs[0]
	way := synWay(walledCase, 1)
	at := leg.Shape[len(leg.Shape)-1]
	if leg.Edges[len(leg.Edges)-1].WayID != way || fx.distance(t, at, tc.req.Intermediates[0]) > 1 {
		t.Fatal("expected warned arrival on the private road")
	}
	p, _ := fx.avoiding(t)
	pos := offerPoint(at, way)
	from := tc.req.Origin
	checkStopOffer(t, p, from, pos, planner.OfferWithheld)
	checkWarnedOffer(t, base, pos, planner.OfferEligible)
	pos.Feature.NamedByMarkedSite = true
	checkWarnedOffer(t, base, pos, planner.OfferWithheld)
	// Sharing a private way ID with the visit doesn't admit extra travel.
	beyond := offerPoint(planner.Point{Latitude: 57.2455, Longitude: 11.703}, way)
	if slices.Contains(leg.Shape, beyond.At) {
		t.Fatal("expected point past the entered location")
	}
	fx.offerArrival(t, from, beyond)
	checkWarnedOffer(t, base, beyond, planner.OfferWithheld)
}

// #271 layout 2: the first marking requires a warning even when the
// destination falls before the gate on the next, unsplit OSM way.
func TestStopOfferBeyondGateOnWarnedWay(t *testing.T) {
	fx := setUp(t)
	j := bothCase
	gate, markedWay, unsplit := wNode(j, 4), wWay(j, 2), wWay(j, 3)
	synthetic271(t, fx.opl.nodes, "node", gate, gateTags)
	synthetic271(t, fx.opl.ways, "way", markedWay, backwardTags)
	for _, k := range []int{1, 3, 4} {
		synthetic271(t, fx.opl.ways, "way", wWay(j, k), nil)
	}
	fx.on(t, markedWay, wNode(j, 2), wNode(j, 3))
	fx.on(t, unsplit, wNode(j, 3), gate, wNode(j, 5))
	fx.isolated(t, wWay(j, 1), markedWay, unsplit, wWay(j, 4))
	from := planner.Point{Latitude: 57.044, Longitude: 11.701}
	near := planner.Point{Latitude: 57.044, Longitude: 11.70675}
	far := planner.Point{Latitude: 57.044, Longitude: 11.70825}
	g := fx.opl.nodes[gate]
	if !(near.Longitude < g.lon && g.lon < far.Longitude && g.lat == near.Latitude) {
		t.Fatal("gate must separate positions")
	}
	base := fx.warnedOfferBase(t, from, near)
	leg := base.Promotion().Route.Legs[0]
	if len(leg.Marked) != 1 || leg.Marked[0].OSMID != markedWay || leg.Edges[len(leg.Edges)-1].WayID != unsplit || leg.Shape[len(leg.Shape)-1] != near {
		t.Fatal("expected warning only for the way before the gate")
	}
	checkWarnedOffer(t, base, offerPoint(near, unsplit), planner.OfferEligible)
	beyond := offerPoint(far, unsplit)
	hits := fx.offerArrival(t, from, beyond)
	if !slices.ContainsFunc(hits, func(c planner.Crossing) bool { return c.Kind == "barrier" && c.OSMID == gate }) {
		t.Fatalf("missing gate: %v", hits)
	}
	checkWarnedOffer(t, base, beyond, planner.OfferWithheld)
}

// #253 case 0 has an unmarked bypass to the same point beyond the
// car park. An obstructed first answer isn't evidence of no access.
func TestStopOfferPublicBypass(t *testing.T) {
	fx := setUp(t)
	ac := ac1Area
	fx.areaPremise(t, ac, true)
	pos := offerPoint(ac.to(), areaWay(ac.c, 5))
	if hits := fx.offerArrival(t, ac.from(), pos); len(hits) == 0 {
		t.Fatal("expected shortcut through marked parking")
	}
	p, routing := fx.avoiding(t)
	checkStopOffer(t, p, ac.from(), pos, planner.OfferEligible)
	if len(routing.avoids) < 2 || len(routing.avoids[1]) == 0 {
		t.Fatal("offer never checked the bypass")
	}
}

// #303 supplies the membership verdict. #253 case 15 supplies real
// permissive parking and an unmarked road right through the position.
func TestStopOfferSiteOverridesPermissiveParking(t *testing.T) {
	fx := setUp(t)
	ac := permittedArea
	fx.drivenThrough(t, ac)
	kind, id := ac.feature()
	park := premise(t, fx.opl.ways, "way", id, map[string]string{"amenity": "parking", "motor_vehicle": "yes"})
	pos := offerPoint(planner.Point{Latitude: 56.89, Longitude: 11.70375}, ac.inside())
	if !fx.ring(t, park.nodes).holds(pos.At.Longitude, pos.At.Latitude) {
		t.Fatal("position outside permissive parking")
	}
	pos.Feature.OSMType, pos.Feature.OSMID = kind, id
	if hits := fx.offerArrival(t, ac.from(), pos); len(hits) != 0 {
		t.Fatalf("expected clear arrival: %v", hits)
	}
	p, _ := fx.avoiding(t)
	checkStopOffer(t, p, ac.from(), pos, planner.OfferEligible)
	pos.Feature.NamedByMarkedSite = true
	checkStopOffer(t, p, ac.from(), pos, planner.OfferWithheld)
	j := fx.planned(t, planner.Request{Origin: ac.from(), PlacedStops: []planner.PlacedStop{{At: pos.At, AccessConfirmedAt: &pos.At}}, Destination: ac.to()})
	if len(j.Legs) != 2 || !j.LocationEnd(1).UserStop || j.Legs[0].Warned || j.Legs[1].Warned {
		t.Fatal("expected confirmed visit through permissive parking")
	}
}
