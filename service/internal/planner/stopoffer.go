package planner

import (
	"context"
	"errors"
	"fmt"
)

// StopOffer is only the access decision for a system pick. It never
// supplies a stop, a price, or permission to drive a leg.
type StopOffer uint8

const (
	OfferWithheld StopOffer = iota
	OfferEligible
	OfferPlacementOnly
)

var ErrPlacementRequired = errors.New("stop requires separate driver placement and access confirmation")

// Accept cannot convert a zone choice into a driver placement (FR-140).
// Only Request.PlacedStops can supply a confirmed point.
func (o StopOffer) Accept() error {
	switch o {
	case OfferEligible:
		return nil
	case OfferPlacementOnly:
		return ErrPlacementRequired
	default:
		return errors.New("stop was not offered")
	}
}

func (pos StoppingPosition) offer() StopOffer {
	f := pos.Feature
	if !f.identified() || !validPoint(pos.At) || pos.DrivingWayID <= 0 {
		return OfferWithheld
	}
	if f.Kind == MappedParking {
		if !f.SiteChecked || f.NamedByMarkedSite {
			return OfferWithheld
		}
		if f.Restriction == RestrictionRecorded {
			return OfferPlacementOnly
		}
	}
	if f.Restriction != NoRestrictionRecorded || f.Kind == MappedServiceRoad && (f.OSMType != "w" || f.OSMID != pos.DrivingWayID) {
		return OfferWithheld
	}
	return OfferEligible
}

// An independent probe cannot establish membership by asserting a clean
// feature. Preserve a known veto even if the current lookup finds no mark.
func (pos StoppingPosition) checkedOffer(ctx context.Context, sites parkingSites, load AccessLoad) (StopOffer, error) {
	if err := pos.Feature.checkParkingSite(ctx, sites, load); err != nil {
		return OfferWithheld, err
	}
	return pos.offer(), nil
}

func (f *StopFeature) checkParkingSite(ctx context.Context, sites parkingSites, load AccessLoad) error {
	if sites != nil && f.Kind == MappedParking && f.identified() && !f.NamedByMarkedSite {
		named, err := sites.ParkingSite(ctx, load, f.OSMType, f.OSMID)
		if err != nil {
			return fmt.Errorf("%w: checking parking membership: %w", ErrAccessUnchecked, err)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		f.SiteChecked, f.NamedByMarkedSite = true, named
	}
	return nil
}

// SelectStopOffer probes an independent connection from the road to an
// identified car position. Neither end confers an entered run. Only a
// DetourBase can supply a checked warned visit.
func (p *Planner) SelectStopOffer(ctx context.Context, from Point, pos StoppingPosition) (StopOffer, error) {
	if err := ctx.Err(); err != nil {
		return OfferWithheld, err
	}
	if p == nil || p.markings == nil || p.data == nil || p.zones == nil {
		return OfferWithheld, ErrAccessUnchecked
	}
	if !validPoint(from) || !validPoint(pos.At) || pos.DrivingWayID <= 0 || !pos.Feature.identified() {
		return OfferWithheld, nil
	}
	var load AccessLoad
	sites, _ := p.markings.(parkingSites)
	if sites != nil && pos.Feature.Kind == MappedParking {
		var err error
		load, err = p.oneExtract(ctx)
		if err != nil {
			return OfferWithheld, err
		}
	}
	offer, err := pos.checkedOffer(ctx, sites, load)
	if err != nil || offer == OfferWithheld {
		return OfferWithheld, err
	}
	// The offer-only copy cannot loosen actual service.
	probe := *p
	if offer == OfferPlacementOnly && pos.Feature.OSMType != "n" {
		probe.markings = parkingApproach{p.markings, pos.Feature}
	}
	leg, err := probe.PlanLeg(ctx, LegEnd{At: from}, LegEnd{At: pos.At})
	if ctx.Err() != nil {
		return OfferWithheld, ctx.Err()
	}
	if !errors.Is(err, ErrAccessUnchecked) && (errors.Is(err, ErrCrossesMarking) || errors.Is(err, ErrNoRoute)) {
		return OfferWithheld, nil
	}
	if err != nil {
		return OfferWithheld, err
	}
	if sites != nil && pos.Feature.Kind == MappedParking {
		if err := p.checkDetourLoad(ctx, load); err != nil {
			return OfferWithheld, err
		}
	}
	stop := DrivingStop{At: pos.At, WayID: pos.DrivingWayID}
	if !stop.arrival(leg) {
		return OfferWithheld, nil
	}
	return offer, nil
}

// Only the establishing parking polygon's own area crossing is exempt.
// Keep independently marked aisles, barriers and overlapping areas.
type parkingApproach struct {
	AccessMarkings
	parking StopFeature
}

func (m parkingApproach) Crossings(ctx context.Context, edges []Edge) ([]Crossing, error) {
	all, err := m.AccessMarkings.Crossings(ctx, edges)
	if err != nil {
		return nil, err
	}
	var other []Crossing
	for _, c := range all {
		if c.Edge < 0 || c.Edge >= len(edges) {
			return nil, ErrAccessUnchecked
		}
		if !m.parking.owns(featureOf(c)) {
			other = append(other, c)
		}
	}
	return other, nil
}

func (f StopFeature) owns(mark feature) bool {
	return f.Kind == MappedParking && f.Restriction == RestrictionRecorded && f.OSMType != "n" &&
		mark == (feature{kind: "area", osmType: f.OSMType, id: f.OSMID})
}

// SelectStopOffer considers only a visit already present on this exact
// no-stop leg. A copied Journey, a caller's warning or a longer stretch
// of the same way cannot authorize any additional travel (#300).
func (b DetourBase) SelectStopOffer(ctx context.Context, legIndex int, pos StoppingPosition) (StopOffer, error) {
	if b.planner == nil || b.planner.markings == nil || b.planner.data == nil || b.road == nil || legIndex < 0 || legIndex >= len(b.road.Route.Legs) {
		return OfferWithheld, ErrNotCorresponding
	}
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return OfferWithheld, err
	}
	// Independent probes have only the exact way. Classification supplies
	// the actual validated junction below, never caller-asserted joined ways.
	car := DrivingStop{At: pos.At, WayID: pos.DrivingWayID}
	selection := b.roadOffers()
	if selection.route.Legs[legIndex].Warned || (pos.Feature.Kind == MappedParking && pos.Feature.OSMType == "n") {
		// Keep the occurrence index and both sides of a shared vertex.
		selection.visits = make(map[Point][]offerVisit)
		selection.indexLeg(legIndex)
	} else {
		selection.route = Journey{Legs: b.road.Route.Legs[legIndex : legIndex+1]}
	}
	offer, err := selection.selectOffer(ctx, pos, &car)
	if errors.Is(err, ErrStopNotOnRoute) {
		return OfferWithheld, nil
	}
	if err != nil {
		return OfferWithheld, err
	}
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return OfferWithheld, err
	}
	return offer, nil
}

// Index the exact visits once per classification. Only map evidence is
// shared. The validated stopping ways can differ even at the same node.
type offerVisit struct{ leg, vertex int }

type offerSelection struct {
	planner *Planner
	load    AccessLoad
	route   Journey
	visits  map[Point][]offerVisit
	runs    map[int]map[int][]feature
}

func (b DetourBase) roadOffers() *offerSelection {
	return &offerSelection{planner: b.planner, load: b.load, route: b.road.Route, runs: make(map[int]map[int][]feature)}
}

// atVisit narrows a copy to the discovered vertex, sharing the run
// cache across picks. Discovery counts both copies of a waypoint.
func (s offerSelection) atVisit(at Point, index int) *offerSelection {
	s.visits = make(map[Point][]offerVisit)
	for i, leg := range s.route.Legs {
		if index >= 0 && index < len(leg.Shape) {
			s.visits[at] = []offerVisit{{leg: i, vertex: index}}
			break
		}
		index -= len(leg.Shape)
	}
	return &s
}

func (s *offerSelection) indexLeg(i int) {
	for v, at := range s.route.Legs[i].Shape {
		s.visits[at] = append(s.visits[at], offerVisit{i, v})
	}
}

// Every crossing of an ordinary checked leg belongs to an admitted
// entered run. Keep public travel beyond that run without transferring
// the permission to stop on a marked edge. An edge hit alone cannot
// establish which part of the edge is clear.
func (s *offerSelection) runMarks(ctx context.Context, i int) (map[int][]feature, error) {
	if cached, ok := s.runs[i]; ok {
		return cached, nil
	}
	l := s.route.Legs[i]
	hits, err := s.planner.markings.Crossings(ctx, l.Edges)
	if err != nil {
		return nil, fmt.Errorf("%w: stop approach: %w", ErrAccessUnchecked, err)
	}
	var marks map[int][]feature
	if len(hits) > 0 {
		marks = make(map[int][]feature)
		starts := make([]int, len(l.Edges)+1)
		for k, edge := range l.Edges {
			starts[k+1] = starts[k] + len(edge.Shape) - 1
		}
		for _, hit := range hits {
			if hit.Edge < 0 || hit.Edge >= len(l.Edges) {
				return nil, ErrAccessUnchecked
			}
			lo, hi := starts[hit.Edge], starts[hit.Edge+1]
			if lo < 0 || hi <= lo || hi >= len(l.Shape) {
				return nil, ErrAccessUnchecked
			}
			// A run of repeated coordinates is one visit, as in DrivingStop.visit.
			for lo > 0 && l.Shape[lo-1] == l.Shape[lo] {
				lo--
			}
			for hi+1 < len(l.Shape) && l.Shape[hi+1] == l.Shape[hi] {
				hi++
			}
			for v := lo; v <= hi; v++ {
				marks[v] = append(marks[v], featureOf(hit))
			}
		}
	}
	if s.runs == nil {
		s.runs = make(map[int]map[int][]feature)
	}
	s.runs[i] = marks
	return marks, ctx.Err()
}

func (s *offerSelection) selectOffer(ctx context.Context, pos StoppingPosition, car *DrivingStop) (StopOffer, error) {
	if ctx == nil {
		return OfferWithheld, ErrAccessUnchecked
	}
	if err := ctx.Err(); err != nil {
		return OfferWithheld, err
	}
	if s == nil || s.planner == nil || s.planner.markings == nil || car == nil {
		return OfferWithheld, ErrAccessUnchecked
	}
	if !car.matchesPosition(pos) {
		return OfferWithheld, nil
	}
	if pos.Feature.Kind == MappedParking && pos.Feature.OSMType == "n" {
		car = &DrivingStop{At: pos.At, WayID: pos.DrivingWayID}
	}
	sites, _ := s.planner.markings.(parkingSites)
	offer, err := pos.checkedOffer(ctx, sites, s.load)
	if err != nil || offer == OfferWithheld {
		return OfferWithheld, err
	}
	if s.visits == nil {
		s.visits = make(map[Point][]offerVisit)
		for i := range s.route.Legs {
			s.indexLeg(i)
		}
	}
	for _, visit := range s.visits[pos.At] {
		i, v := visit.leg, visit.vertex
		if !car.onRoute(s.route, i, v) {
			continue
		}
		l := s.route.Legs[i]
		if l.Warned {
			if len(s.visits[pos.At]) != 1 {
				return OfferWithheld, nil
			}
			if s.route.ordinary == nil {
				return OfferWithheld, ErrAccessUnchecked
			}
			if s.route.ordinary.load != s.load {
				return OfferWithheld, ErrExtractMismatch
			}
			if !s.route.unchangedWarning(i) {
				return OfferWithheld, nil
			}
			return offer, ctx.Err()
		}
		marks, err := s.runMarks(ctx, i)
		if err != nil {
			return OfferWithheld, err
		}
		for _, mark := range marks[v] {
			if !pos.Feature.owns(mark) {
				return OfferWithheld, nil
			}
		}
		return offer, ctx.Err()
	}
	return OfferWithheld, ErrStopNotOnRoute
}
