package planner

import (
	"cmp"
	"context"
	"errors"
	"math/big"
	"slices"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// ErrReviewBudget means a verified price exceeds the absolute ceiling.
var ErrReviewBudget = errors.New("review selection exceeds the additional-time ceiling")

// Only immutable search data survives presentation. In particular neither
// the request's value function nor the display callback belongs to a review.
type reviewTerms struct {
	budget               timeBudget
	fastest              Journey
	zones                promotedZones
	unmapped, incomplete string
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
	return s, id > 0 && d.road == r.base.road && d.individuals == nil && c.zone.ID == id &&
		c.matchesReviewUse(ReviewReplacement) && s.Uncertainty == c.uncertainty && s.Uncertainty.StoppingUnverified
}

func (r *reviewIndex) bindTerms(ctx context.Context, a Alternative, roads []Promotion, budget timeBudget, value ZoneValue, zones promotedZones, view RecommendationView) {
	road := r.base.road.Route
	if len(a.Stops) == 0 || !road.same(a.Journey) || slices.ContainsFunc(road.Legs, func(l Leg) bool { return l.Warned || len(l.Marked) != 0 }) {
		return
	}
	for _, s := range a.Stops {
		if original, ok := r.priced(s.Zone); !ok || original != s {
			return
		}
	}
	fastest := road
	for _, p := range roads {
		if p.Route.DrivingTime() < fastest.DrivingTime() {
			fastest = p.Route
		}
	}
	t := &reviewTerms{
		budget: budget, fastest: fastest, zones: zones,
		unmapped: view.UnmappedApproachNotice, incomplete: view.IncompleteProfileNotice,
		options: make(map[int32]reviewOption),
	}
	var stops []Stop
	for _, id := range r.order {
		if s, ok := r.priced(id); ok {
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

// Only a single edit shares successful replacement checks between its
// two reports. Both still check the publication before and after assembly.
type reviewVisit struct {
	base     DetourBase
	zone     corridor.Zone
	position StoppingPosition
	vertex   int
	stop     Stop
}

type reviewChecks map[int32]reviewVisit

func (r *reviewIndex) reviewReport(ctx context.Context, ids []int32, checked reviewChecks) (PresentedAlternative, error) {
	var empty PresentedAlternative
	if ctx == nil || r == nil || r.terms == nil || r.base.road == nil || r.base.planner == nil {
		return empty, ErrReviewStale
	}
	b := r.base
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return empty, reviewFailure(ctx, err)
	}
	road := b.road.Route
	if slices.ContainsFunc(road.Legs, func(l Leg) bool { return l.Warned || len(l.Marked) != 0 }) {
		return empty, ErrReviewStale
	}
	seen := make(map[int32]bool, len(ids))
	a := Alternative{Base: road, Journey: road, Stops: make([]Stop, 0, len(ids))}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return empty, err
		}
		if id <= 0 || seen[id] {
			return empty, ErrReviewChange
		}
		seen[id] = true
		s, ok := r.priced(id)
		if !ok {
			return empty, ErrReviewStale
		}
		a.Stops = append(a.Stops, s)
	}
	slices.SortStableFunc(a.Stops, compareReviewVisits)
	if _, _, err := budgetLegs(road, a.Stops); err != nil {
		return empty, ErrReviewStale
	}
	t := r.terms
	cost, err := t.assess(ctx, a)
	if err != nil {
		return empty, err
	}
	for _, s := range a.Stops {
		candidate := r.candidates[s.Zone]
		c := candidate.candidate
		visit := reviewVisit{b, c.zone, c.reviewPosition, c.routeIndex, s}
		if previous, ok := checked[s.Zone]; ok && previous == visit {
			continue
		}
		offer, err := b.CheckReviewAccess(ctx, candidate, ReviewReplacement)
		if err != nil || offer != OfferEligible {
			return empty, reviewFailure(ctx, err)
		}
		if checked != nil {
			checked[s.Zone] = visit
		}
	}
	a.JourneyTotal, a.Stretch = cost.Total, !cost.WithinLimit
	a.Base, a.Journey = selectionCopy(road), selectionCopy(road)
	view := RecommendationView{UnmappedApproachNotice: t.unmapped, IncompleteProfileNotice: t.incomplete}
	report, err := view.present(a, t.zones)
	if err == nil {
		_, err = report.MapZones()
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
	if !ok {
		return nil, ErrReviewStale
	}
	at := r.candidates[rejected].candidate.position.At
	type choice struct {
		id       int32
		sameLeg  bool
		distance float64
		cost     time.Duration
	}
	var choices []choice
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
