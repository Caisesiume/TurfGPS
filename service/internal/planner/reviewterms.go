package planner

import (
	"cmp"
	"context"
	"errors"
	"math/big"
	"reflect"
	"slices"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// ErrReviewBudget means a verified price exceeds the absolute ceiling.
var ErrReviewBudget = errors.New("review selection exceeds the additional-time ceiling")

// Only immutable search data survives presentation. In particular neither
// the request's value function nor the display callback belongs to a review.
type reviewTerms struct {
	drive                *warnedDrive
	staleCopy            bool
	budget               timeBudget
	fastest              Journey
	zones                promotedZones
	unmapped, incomplete string
	original             []Stop
	groups               map[int32]Stop
	options              map[int32]reviewOption
}

type reviewOption struct {
	leg  int
	rate *big.Rat
}

// Share the original preference lookup across curation and review binding.
func rememberReviewValues(value ZoneValue) ZoneValue {
	if value == nil {
		return nil
	}
	values := make(map[int32]float64)
	return func(id int32) (float64, error) {
		if v, ok := values[id]; ok {
			return v, nil
		}
		v, err := value(id)
		if err == nil {
			values[id] = v
		}
		return v, err
	}
}

func (r *reviewIndex) priced(id int32) (Stop, bool) {
	d := r.candidates[id]
	c := d.candidate
	s := c.estimate.Stop()
	// Never mix position-only walking checks into a prefix review.
	if len(r.prefixes) > 0 && c.class == AccessParkAndWalk && d.prefix == nil {
		return Stop{}, false
	}
	if d.prefix != nil && (s != d.prefix.member || !reflect.DeepEqual(c, d.prefix.frozen)) {
		return Stop{}, false
	}
	return s, id > 0 && d.road == r.base.road && d.individuals == nil && c.zone.ID == id &&
		c.matchesReviewUse(ReviewReplacement) && s.Uncertainty == c.uncertainty && s.Uncertainty.StoppingUnverified
}

// An edit retains classification evidence for exactly its own visits.
// The original index and exclusion history are never exposed by the report.
func (r *reviewIndex) provePrivate(a *PresentedAlternative) bool {
	proof := &reviewIndex{reviewPool: r.reviewPool, shown: make(map[int32]int, len(a.Stops))}
	for _, p := range a.Stops {
		for _, id := range p.ZoneIDs() {
			proof.shown[id]++
		}
		if p.additional != nil && r.terms != nil {
			original, ok := r.terms.groups[p.Zone]
			if !ok {
				return false
			}
			if proof.rebuilt == nil {
				proof.rebuilt = make(map[Stop]Stop)
			}
			proof.rebuilt[p.Stop] = original
		}
	}
	a.privateProof = proof
	_, ok := a.PrivateVisits()
	return ok
}

func (r *reviewIndex) privateOption(s Stop, zones promotedZones) bool {
	d := r.candidates[s.Zone]
	if s.access == AccessParkAndWalk && (d.prefix == nil || !r.base.prefixEligible(d)) {
		return false
	}
	c := d.candidate
	z := zones[s.Zone]
	if z.ID != s.Zone || z.Name != c.zone.Name || z.Point != (Point{Latitude: c.zone.Latitude, Longitude: c.zone.Longitude}) {
		return false
	}
	road := r.base.road.Route
	return r.provePrivate(&PresentedAlternative{Base: road, Journey: road, Stops: []PresentedStop{{Stop: s}}})
}

func (r *reviewIndex) bindTerms(ctx context.Context, a Alternative, roads []Promotion, budget timeBudget, value ZoneValue, zones promotedZones, view RecommendationView) {
	road := r.base.road.Route
	if len(a.Stops) == 0 || !r.base.matchesReviewRoad(a.Base) || !r.base.matchesReviewRoad(a.Journey) {
		return
	}
	var drive *warnedDrive
	if road.hasReviewWarning() {
		report, err := view.present(a, zones)
		if err != nil || len(road.placed) != 0 || !r.provePrivate(&report) {
			return
		}
		drive = road.ordinary
	}
	groups := make(map[int32]Stop)
	for _, s := range a.Stops {
		if s.additional == nil {
			if original, ok := r.priced(s.Zone); !ok || original != s {
				return
			}
			continue
		}
		if r.prefixes[s.additional] != s {
			return
		}
		ids := s.ZoneIDs()
		rebuilt, err := r.prefixStop(ctx, ids, s)
		if err != nil || !reflect.DeepEqual(rebuilt, s) {
			return
		}
		for _, id := range ids {
			if r.shown[id] != 1 {
				return
			}
			groups[id] = s
		}
	}
	fastest := road
	for _, p := range roads {
		if p.Route.DrivingTime() < fastest.DrivingTime() {
			fastest = p.Route
		}
	}
	t := &reviewTerms{
		staleCopy: drive != nil && (a.Base.ZoneDataStale || a.Journey.ZoneDataStale || road.ZoneDataStale || drive.route.ZoneDataStale),
		drive:     drive, original: slices.Clone(a.Stops), groups: groups, budget: budget, fastest: fastest, zones: zones,
		unmapped: view.UnmappedApproachNotice, incomplete: view.IncompleteProfileNotice,
		options: make(map[int32]reviewOption),
	}
	if drive != nil {
		if _, err := t.assess(ctx, a); err != nil {
			return
		}
	}
	var stops []Stop
	for _, id := range r.order {
		if s, ok := r.priced(id); ok && (drive == nil || r.privateOption(s, zones)) {
			stops = append(stops, s)
		}
	}
	slices.SortStableFunc(stops, compareReviewVisits)
	_, legs, err := budgetLegs(road, stops)
	if err != nil {
		return
	}
	// Use the same value per checked visit time as chooseLegVisits. A
	// singleton already over the ceiling cannot fit any later selection.
	all := make([]Alternative, len(stops)+1)
	all[0] = Alternative{Base: fastest, Journey: fastest}
	for i := range stops {
		all[i+1] = Alternative{Base: road, Journey: road, Stops: stops[i : i+1]}
	}
	checked, err := budget.assess(ctx, all)
	if err != nil {
		return
	}
	for i, s := range stops {
		if ctx.Err() != nil {
			return
		}
		if !checked[i+1].WithinCeiling {
			continue
		}
		worth, err := checkedWorth(all[i+1], value)
		if err != nil {
			return
		}
		rate := new(big.Rat).SetFloat64(worth)
		t.options[s.Zone] = reviewOption{leg: legs[i], rate: rate.Quo(rate, big.NewRat(int64(s.Time), 1))}
	}
	r.terms = t
}

func compareReviewVisits(a, b Stop) int { return cmp.Compare(*a.routeVertex, *b.routeVertex) }

func (t *reviewTerms) assess(ctx context.Context, a Alternative) (TimeAssessment, error) {
	checked, err := t.budget.assess(ctx, []Alternative{{Base: t.fastest, Journey: t.fastest}, a})
	if err != nil {
		return TimeAssessment{}, reviewFailure(ctx, err)
	}
	if !checked[1].WithinCeiling {
		return TimeAssessment{}, ErrReviewBudget
	}
	return checked[1], nil
}

// Legacy position checks can be reused within one edit. Prefix evidence
// is replayed for every report. Keep both sets of IDs for target checks.
type reviewVisit struct {
	base     DetourBase
	zone     corridor.Zone
	position StoppingPosition
	vertex   int
	stop     Stop
}

type reviewChecks map[int32]reviewVisit

func (r *reviewIndex) reviewReport(ctx context.Context, selection reviewSelection, bound ReserveBound, checked reviewChecks) (PresentedAlternative, error) {
	var empty PresentedAlternative
	if ctx == nil || r == nil || r.terms == nil || r.base.road == nil || r.base.planner == nil {
		return empty, ErrReviewStale
	}
	b := r.base
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return empty, reviewFailure(ctx, err)
	}
	road := b.road.Route
	drive := r.terms.drive
	if (drive != nil) != road.hasReviewWarning() || drive != nil && (road.ordinary != drive || len(road.placed) != 0) {
		return empty, ErrReviewStale
	}
	if drive != nil && (len(selection.accepted) > 1 || (len(selection.accepted) == 1) != (selection.private != nil)) {
		return empty, ErrReviewStale
	}
	// Confirmation covers the entire drive, even after the last removal.
	if drive != nil {
		for _, leg := range drive.route.Legs {
			if err := b.planner.recheckReviewLeg(ctx, leg); err != nil {
				return empty, err
			}
		}
	}
	ids := selection.pricedIDs()
	stops, err := r.reviewStops(ctx, ids)
	if err != nil {
		return empty, err
	}
	a := Alternative{Base: road, Journey: road, Stops: stops}
	if _, _, err := budgetLegs(road, a.Stops); err != nil {
		return empty, ErrReviewStale
	}
	t := r.terms
	cost, err := t.assess(ctx, a)
	if err != nil {
		return empty, err
	}
	mode := checkPositionOnly
	if drive != nil {
		mode = checkPrivateVisit
	}
	for _, id := range ids {
		candidate := r.candidates[id]
		if drive != nil {
			if _, ok := t.options[id]; !ok || !r.privateOption(candidate.candidate.estimate.stop, t.zones) {
				return empty, ErrReviewStale
			}
		}
		s := candidate.candidate.estimate.stop
		c := candidate.candidate
		visit := reviewVisit{b, c.zone, c.reviewPosition, c.routeIndex, s}
		if candidate.prefix != nil {
			if err := b.replayPrefix(ctx, candidate); err != nil {
				return empty, err
			}
		} else if previous, ok := checked[s.Zone]; ok && previous == visit {
			continue
		} else {
			offer, err := b.checkReviewAccess(ctx, candidate, ReviewReplacement, mode)
			if err != nil || offer != OfferEligible {
				return empty, reviewFailure(ctx, err)
			}
		}
		if checked != nil {
			checked[s.Zone] = visit
		}
	}
	a.JourneyTotal, a.Stretch = cost.Total, !cost.WithinLimit
	var upper *time.Duration
	if len(selection.accepted) > 0 {
		total, err := r.joinReserves(ctx, &a, selection, bound, checked)
		if err != nil {
			return empty, err
		}
		upper = &total
	}
	a.Base, a.Journey = selectionCopy(road), selectionCopy(road)
	view := RecommendationView{UnmappedApproachNotice: t.unmapped, IncompleteProfileNotice: t.incomplete}
	report, err := view.present(a, t.zones)
	if err == nil {
		report.JourneyUpper = upper
		for i := range report.Stops {
			s := &report.Stops[i]
			if selection.accepted[s.Zone] {
				s.ReserveUpperBound = bound.duration
				s.mapZones[0].path = s.path
				if drive != nil {
					report.privateReserve = &privateReserveReport{binding: *selection.private, stop: s.Stop, total: report.JourneyTotal}
				}
			}
		}
		_, err = report.MapZones()
		if drive != nil && !r.provePrivate(&report) {
			return empty, ErrReviewStale
		}
	}
	if err != nil {
		return empty, ErrReviewStale
	}
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return empty, reviewFailure(ctx, err)
	}
	return report, nil
}

// Stay on the same journey leg first. Break equal value rates by proximity,
// then cost and ID. Distance is a locality tie-breaker, never a price.
func (r *reviewIndex) reviewOrder(ctx context.Context, rejected int32, current, excluded map[int32]bool) ([]int32, error) {
	if ctx == nil || r == nil || r.terms == nil {
		return nil, ErrReviewStale
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !current[rejected] {
		return nil, ErrReviewChange
	}
	options := r.terms.options
	from, ok := options[rejected]
	c := r.candidates[rejected].candidate
	at := c.position.At
	if !ok {
		// A rejected reserve has a checked occurrence but no ranking or price.
		if !c.reserveTraversalOK() {
			return nil, ErrReviewStale
		}
		at = c.reviewPosition.At
		_, legs, err := budgetLegs(r.base.road.Route, []Stop{{At: at, routeVertex: &c.routeIndex}})
		if err != nil {
			return nil, ErrReviewStale
		}
		from.leg = legs[0]
	}
	type choice struct {
		id       int32
		sameLeg  bool
		distance float64
		cost     time.Duration
	}
	var choices []choice
	retained := make(map[int]bool)
	if r.terms.drive != nil {
		for id := range current {
			if id != rejected {
				retained[r.candidates[id].candidate.routeIndex] = true
			}
		}
	}
	for id, opt := range options {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if current[id] || excluded[id] {
			continue
		}
		s, ok := r.priced(id)
		if !ok {
			continue
		}
		if r.terms.drive != nil && (retained[*s.routeVertex] || !r.privateOption(s, r.terms.zones)) {
			continue
		}
		choices = append(choices, choice{
			id: id, sameLeg: opt.leg == from.leg, distance: endDistance(at, s.At), cost: s.Time,
		})
	}
	slices.SortFunc(choices, func(a, b choice) int {
		if a.sameLeg != b.sameLeg {
			if a.sameLeg {
				return -1
			}
			return 1
		}
		return cmp.Or(
			options[b.id].rate.Cmp(options[a.id].rate),
			cmp.Compare(a.distance, b.distance),
			cmp.Compare(a.cost, b.cost),
			cmp.Compare(a.id, b.id),
		)
	})
	ids := make([]int32, len(choices))
	for i, c := range choices {
		ids[i] = c.id
	}
	return ids, ctx.Err()
}
