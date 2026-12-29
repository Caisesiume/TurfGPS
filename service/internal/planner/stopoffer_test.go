package planner

import (
	"context"
	"errors"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestOfferOnServiceRun(t *testing.T) {
	t.Parallel()
	b, checks := discoveryFixture(t, 1)
	leg := b.road.Route.Legs[0]
	id := leg.Edges[0].WayID
	// An otherwise eligible service way in a marked enclosing area.
	source := b.planner.markings.(roadSample)
	source.AccessMarkings = &tableFake{areas: map[int64]bool{id: true}}
	b.planner.markings = source
	engine := b.planner.routing.(routeBatch).RoutingProvider.(*network)
	engine.connections = [][]int64{{id}}
	b.road.Zones[0].Latitude, b.road.Zones[0].Longitude = shops.Latitude, shops.Longitude
	checks.BasePrice = func(context.Context, corridor.Zone, StoppingPosition, StoppingRoad, AccessClass) (Stop, error) {
		t.Fatal("marked area reached pricing")
		return Stop{}, nil
	}
	got, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil || len(got) != 1 {
		t.Fatal(err)
	}
	if _, ok := got[0].Candidate().Estimate(); ok || len(engine.asked) != 0 || got[0].Candidate().Class() != AccessExcluded {
		t.Fatal("marked run admitted")
	}
}

func offerParking() StoppingPosition {
	return StoppingPosition{At: shops, DrivingWayID: 2, Feature: StopFeature{Kind: MappedParking, OSMType: "w", OSMID: 777, Restriction: NoRestrictionRecorded, SiteChecked: true}}
}

func TestStopOfferConnections(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		table *tableFake
		want  StopOffer
	}{
		{"clear", &tableFake{}, OfferEligible},
		{"gate", &tableFake{barriers: map[int64][]int64{1: {8}}}, OfferWithheld},
		{"private approach", &tableFake{marked: map[int64]bool{1: true}}, OfferWithheld},
		{"enclosing area", &tableFake{areas: map[int64]bool{2: true}}, OfferWithheld},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := plannerOn(t, &scripted{answers: [][]int64{{1, 2}}}, tc.table)
			for range 2 {
				got, err := p.SelectStopOffer(t.Context(), home, offerParking())
				if err != nil || got != tc.want || (got.Accept() == nil) != (got == OfferEligible) {
					t.Fatalf("got %v, %v", got, err)
				}
			}
		})
	}
	// A checked alternative car connection clears the same stop.
	p := plannerOn(t, &scripted{answers: [][]int64{{1, 2}, {3, 2}}}, &tableFake{marked: map[int64]bool{1: true}}, AvoidUpTo(1))
	if got, err := p.SelectStopOffer(t.Context(), home, offerParking()); err != nil || got != OfferEligible {
		t.Fatal(got, err)
	}
}

func TestStopOfferPlacementRequiresSeparateConfirmation(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"n", "w"} {
		pos := offerParking()
		pos.Feature.OSMType = kind
		pos.Feature.Restriction = RestrictionRecorded
		table := &tableFake{areas: map[int64]bool{2: kind == "w"}}
		routing := &scripted{answers: [][]int64{{1, 2}}}
		p := plannerOn(t, routing, table)
		got, err := p.SelectStopOffer(t.Context(), home, pos)
		if err != nil || got != OfferPlacementOnly {
			t.Fatal(kind, got, err)
		}
		before := len(routing.asked)
		if !errors.Is(got.Accept(), ErrPlacementRequired) || len(routing.asked) != before {
			t.Fatal("acceptance routed a system visit")
		}
		req := Request{Origin: home, Destination: northBy(50)(shops), PlacedStops: []PlacedStop{{At: shops}}}
		for _, confirmation := range []*Point{nil, &home} {
			req.PlacedStops[0].AccessConfirmedAt = confirmation
			if j, err := p.Plan(t.Context(), req); !errors.Is(err, ErrPlacement) || len(j.Legs) != 0 {
				t.Fatal("unconfirmed placement", err)
			}
		}
		if kind == "w" {
			if _, err := p.PlanLeg(t.Context(), LegEnd{At: home}, LegEnd{At: shops}); !errors.Is(err, ErrCrossesMarking) {
				t.Fatal("parking exemption leaked into routing", err)
			}
			table.marked = map[int64]bool{2: true}
			if got, err := p.SelectStopOffer(t.Context(), home, pos); err != nil || got != OfferWithheld {
				t.Fatal("marked aisle", got, err)
			}
			table.marked = nil
			// A second enclosing feature remains even with the same numeric ID.
			pos.Feature.OSMType = "r"
			if got, err := p.SelectStopOffer(t.Context(), home, pos); err != nil || got != OfferWithheld {
				t.Fatal("other enclosing feature", got, err)
			}
			// An entered run still needs independent evidence. The real area
			// placement is covered against the extract.
			continue
		}
		req.PlacedStops[0].AccessConfirmedAt = &shops
		if j, err := p.Plan(t.Context(), req); err != nil || len(j.Legs) != 2 || !j.LocationEnd(1).UserStop {
			t.Fatal("confirmed placement", err)
		}
	}
}

func warnedOfferBase(t *testing.T) (DetourBase, *network) {
	t.Helper()
	table := &tableFake{barriers: barrierOn(9)}
	engine := &network{table: table, connections: [][]int64{{1, 9, 2}}}
	p, _ := corridorPlanner(t, engine)
	p.markings = table
	if err := AvoidUpTo(3)(p); err != nil {
		t.Fatal(err)
	}
	setTestCap(t, p, 2)
	bases, err := p.DetourBases(t.Context(), Request{Origin: home, Destination: shops, AdditionalTimeLimit: testLimit(t, "180")}, nil)
	if err != nil || len(bases) != 1 || !bases[0].Promotion().Route.Legs[0].Warned {
		t.Fatal("missing warned baseline", err)
	}
	return bases[0], engine
}

func TestStopOfferWarnedVisitAndSite(t *testing.T) {
	t.Parallel()
	base, engine := warnedOfferBase(t)
	before := len(engine.asked)
	pos := offerParking()
	check := func(want StopOffer) {
		t.Helper()
		got, err := base.SelectStopOffer(t.Context(), 0, pos)
		if err != nil || got != want {
			t.Fatal(pos, got, err)
		}
	}
	check(OfferEligible)
	for _, kind := range []string{"n", "w", "r"} {
		pos.Feature.OSMType = kind
		pos.Feature.NamedByMarkedSite = true
		for _, restriction := range []StopRestriction{NoRestrictionRecorded, RestrictionRecorded} {
			pos.Feature.Restriction = restriction
			check(OfferWithheld)
		}
	}
	pos = offerParking()
	pos.At.Longitude += 0.01
	copy := base.Promotion()
	copy.Route.Locations[1] = pos.At
	copy.Route.Legs[0].Shape[3] = pos.At
	copy.Route.Legs[0].Edges[2].Shape[1] = pos.At
	check(OfferWithheld)
	pos.At = shops
	pos.DrivingWayID = 3
	check(OfferWithheld)
	if len(engine.asked) != before {
		t.Fatal("routed another connection for checked visit")
	}
	for _, invalid := range []int{-1, 1} {
		if got, err := base.SelectStopOffer(t.Context(), invalid, offerParking()); got != OfferWithheld || !errors.Is(err, ErrNotCorresponding) {
			t.Fatal(got, err)
		}
	}
	if got, err := (DetourBase{}).SelectStopOffer(t.Context(), 0, offerParking()); got != OfferWithheld || !errors.Is(err, ErrNotCorresponding) {
		t.Fatal(got, err)
	}
	base.load.ID++
	if got, err := base.SelectStopOffer(t.Context(), 0, offerParking()); got != OfferWithheld || !errors.Is(err, ErrExtractMismatch) {
		t.Fatal(got, err)
	}
}

func TestStopOfferMissingEvidence(t *testing.T) {
	t.Parallel()
	routing := &scripted{answers: [][]int64{{2}}}
	p := plannerOn(t, routing, &tableFake{})
	for _, change := range []func(*StoppingPosition){
		func(s *StoppingPosition) { s.Feature.SiteChecked = false },
		func(s *StoppingPosition) { s.Feature.OSMID = 0 },
		func(s *StoppingPosition) { s.DrivingWayID = 0 },
		func(s *StoppingPosition) { s.Feature.Restriction = 0 },
		func(s *StoppingPosition) {
			s.Feature.Kind = MappedServiceRoad
			s.Feature.OSMID = 2
			s.Feature.Restriction = RestrictionRecorded
		},
		func(s *StoppingPosition) { s.Feature.Kind = MappedServiceRoad },
	} {
		pos := offerParking()
		change(&pos)
		if got, err := p.SelectStopOffer(t.Context(), home, pos); err != nil || got != OfferWithheld || got.Accept() == nil {
			t.Fatal(pos, got, err)
		}
	}
	if len(routing.asked) != 0 {
		t.Fatal("incomplete or restricted feature reached routing")
	}
	pos := offerParking()
	pos.DrivingWayID = 1
	if got, err := p.SelectStopOffer(t.Context(), home, pos); err != nil || got != OfferWithheld {
		t.Fatal("arrival on another way", got, err)
	}
}

func TestRecommendationSelectsParkingBeforePrice(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name           string
		checked, named bool
		restriction    StopRestriction
		want           bool
	}{
		{"clear", true, false, NoRestrictionRecorded, true},
		{"membership unknown", false, false, NoRestrictionRecorded, false},
		{"site", true, true, NoRestrictionRecorded, false},
		{"placement only", true, false, RestrictionRecorded, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			zone := []corridor.Zone{{ID: 7, Latitude: shops.Latitude, Longitude: shops.Longitude}}
			p, req := presentationFixture(t, nil, zone, nil)
			p.stopping, p.direct = testRoadPolicy(t), testDirectTolerance(t)
			checks := fixtureChecks(t, map[int32]AccessClass{7: AccessDirectRoad})
			checks.Identify = func(context.Context, corridor.Zone) (StopFeature, *Point, error) {
				pos := offerParking()
				pos.Feature.OSMID = pos.DrivingWayID
				pos.Feature.SiteChecked, pos.Feature.NamedByMarkedSite = tc.checked, tc.named
				pos.Feature.Restriction = tc.restriction
				return pos.Feature, &pos.At, nil
			}
			priced, scored, shown := false, false, false
			price := checks.BasePrice
			checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
				priced = true
				return price(ctx, z, pos, road, class)
			}
			err := p.PresentRecommendations(t.Context(), req, nil, func(ctx context.Context, b DetourBase) ([]DetourCandidate, error) {
				return b.ClassifyAccess(ctx, checks)
			}, func(int32) (float64, error) { scored = true; return 1, nil }, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
				for _, a := range offers {
					shown = shown || len(a.Stops) > 0
				}
				return nil
			}})
			if err != nil || priced != tc.want || scored != tc.want || shown != tc.want {
				t.Fatalf("priced=%v scored=%v shown=%v err=%v", priced, scored, shown, err)
			}
		})
	}
}

func TestOfferBeyondEnteredRun(t *testing.T) {
	t.Parallel()
	b, _ := discoveryFixture(t, 2)
	table := &tableFake{marked: map[int64]bool{8: true, 9: true}, run: admitted(100, 8, 9)}
	engine := &scripted{answers: [][]int64{{8, 9, 1, 2}}}
	p := plannerOn(t, engine, table)
	j, err := p.Plan(t.Context(), Request{Origin: home, Destination: shops})
	if err != nil || j.Legs[0].Warned || len(table.runs) != 1 {
		t.Fatal("missing admitted origin run", err)
	}
	source := b.planner.markings.(roadSample)
	counter := &offerReadCount{AccessMarkings: table}
	source.AccessMarkings = counter
	b.planner.markings = source
	b.planner.routing = engine
	b.road.Route = j
	for i := range b.road.Zones {
		b.road.Zones[i].Latitude, b.road.Zones[i].Longitude = shops.Latitude, shops.Longitude
	}
	checks := fixtureChecks(t, map[int32]AccessClass{1: AccessDirectRoad, 2: AccessDirectRoad}).WithRouteServiceStops(sampleGround)
	got, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil || len(got) != 2 {
		t.Fatal(err)
	}
	for _, candidate := range got {
		pos, ok := candidate.Candidate().Position()
		if !ok || pos.DrivingWayID != 2 || pos.At != shops {
			t.Fatal("public stop lost after admitted origin run", pos)
		}
	}
	if len(engine.asked) != 1 {
		t.Fatal("rerouted from an entered origin", len(engine.asked))
	}
	if counter.calls != 1 {
		t.Fatal("expected one crossing lookup for both visits", counter.calls)
	}
	onRun := offerParking()
	onRun.At, onRun.DrivingWayID = home, 8
	if got, err := b.SelectStopOffer(t.Context(), 0, onRun); err != nil || got != OfferWithheld {
		t.Fatal("origin permission transferred", got, err)
	}
}

type offerReadCount struct {
	AccessMarkings
	calls int
}

func (s *offerReadCount) Crossings(ctx context.Context, edges []Edge) ([]Crossing, error) {
	s.calls++
	return s.AccessMarkings.Crossings(ctx, edges)
}

func TestWarnedOfferCheckedJunction(t *testing.T) {
	t.Parallel()
	b, engine := warnedOfferBase(t)
	before := len(engine.asked)
	counter := &offerReadCount{AccessMarkings: b.planner.markings}
	b.planner.markings = counter
	b.selecting = true
	b.road.stopping, b.road.direct = testRoadPolicy(t), testDirectTolerance(t)
	junction := b.road.Route.Legs[0].Shape[2]
	b.road.resolve = func(context.Context, StoppingPosition) (*DrivingStop, error) {
		return &DrivingStop{At: junction, WayID: 2, NodeID: 8, JoinedWays: []int64{9, 2}}, nil
	}
	for i := range b.road.Zones {
		b.road.Zones[i].ID = int32(i + 1)
		b.road.Zones[i].Latitude, b.road.Zones[i].Longitude = junction.Latitude, junction.Longitude
	}
	checks := fixtureChecks(t, map[int32]AccessClass{1: AccessDirectRoad, 2: AccessDirectRoad})
	checks.Identify = func(context.Context, corridor.Zone) (StopFeature, *Point, error) {
		return offerParking().Feature, &junction, nil
	}
	got, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil || len(got) != 2 {
		t.Fatal(err)
	}
	for _, d := range got {
		e, ok := d.Candidate().Estimate()
		if !ok || !e.Stop().network.permitsStop(junction, 9) {
			t.Fatal("lost the admitted joining way")
		}
	}
	stops, err := b.admittedStops(got)
	if err != nil || len(stops) != 2 {
		t.Fatal(stops, err)
	}
	alts, err := b.planner.buildAlternatives(t.Context(), b.load, []Journey{b.Promotion().Route}, func(context.Context, int, Journey) ([]Stop, error) { return stops, nil })
	if err != nil || len(alts) != 1 || len(alts[0].Stops) != 2 || !alts[0].Journey.unchangedWarning(0) {
		t.Fatal("shared junction changed warned drive", err)
	}
	if counter.calls != 0 || len(engine.asked) != before {
		t.Fatalf("rechecked warning %d times or rerouted", counter.calls)
	}
	// No prior admission for the same coordinates can supply missing
	// per-zone evidence, even within a single classification batch.
	checks.Excluded = func(_ context.Context, z corridor.Zone, pos StoppingPosition) (bool, error) {
		return z.ID == 2 && pos.DrivingWayID == 9, nil
	}
	if _, err := b.ClassifyAccess(t.Context(), checks); !errors.Is(err, ErrStopNotOnRoute) {
		t.Fatal("unadmitted join reused", err)
	}
	checks.Identify = func(context.Context, corridor.Zone) (StopFeature, *Point, error) {
		return StopFeature{Kind: MappedServiceRoad, OSMType: "w", OSMID: 2, Restriction: NoRestrictionRecorded}, &junction, nil
	}
	road := checks.road
	checks.road = func(ctx context.Context, pos StoppingPosition) (StoppingRoad, error) {
		r, err := road(ctx, pos)
		r.service = NoRestrictionRecorded
		return r, err
	}
	if _, err := b.ClassifyAccess(t.Context(), checks); !errors.Is(err, ErrStopNotOnRoute) {
		t.Fatal("service stop transferred to joining way", err)
	}
}
