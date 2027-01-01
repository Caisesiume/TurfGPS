package planner

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
)

// AccessUncertainty records the grounds for FR-088 disclosure. These flags
// convey evidence only. They neither admit a candidate nor price a stop.
type AccessUncertainty struct {
	CoordinateBorderline bool `json:"-"`
	StoppingUnverified   bool
	UnmappedApproach     bool
	IncompleteProfile    bool
}

// PresentedStop pairs a surviving stop with its own access disclosures.
type PresentedStop struct {
	Stop
	AccessNotices     []string
	mapZones          []MapZone
	ReserveUpperBound time.Duration
}

// PresentedAlternative keeps the curated route and visit order.
type PresentedAlternative struct {
	JourneyTotal   time.Duration // Priced subtotal when JourneyUpper is set.
	JourneyUpper   *time.Duration
	Stretch        bool
	Gain           []int32
	Journey        Journey
	Stops          []PresentedStop
	Base           Journey
	review         *reviewIndex
	privateReserve *privateReserveReport
	privateProof   *reviewIndex // Edited visits only. Cannot start another review.
}

// RecommendationView supplies design-owned text and displays one result.
// Show presents the nonempty candidate limit notice for the whole journey
// (FR-066) and each access notice alongside its stop (FR-088). Each access
// notice must state the uncertainty and its corresponding cause.
type RecommendationView struct {
	CandidateLimitNotice    string
	UnmappedApproachNotice  string
	IncompleteProfileNotice string
	Show                    func(ctx context.Context, offers []PresentedAlternative, notice string) error
}

// EvaluatePromoted returns classifications from this base in visit order.
// The planner checks admission before any cost, value or ranking work.
type EvaluatePromoted func(context.Context, DetourBase) ([]DetourCandidate, error)

// PresentRecommendations runs one search from promotion through display.
// Any binding shaped this journey, even on a road removed by curation.
// Never infer a binding from the number of offers, stops or candidates.
func (p *Planner) PresentRecommendations(ctx context.Context, req Request, choose SelectCandidates, evaluate EvaluatePromoted, value ZoneValue, view RecommendationView) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if evaluate == nil || view.Show == nil {
		return errors.New("missing candidate evaluator or recommendation view")
	}
	budget, err := newTimeBudget(req.AdditionalTimeLimit, p.ceiling)
	if err != nil {
		return err
	}
	load, err := p.oneExtract(ctx)
	if err != nil {
		return err
	}
	batch, err := p.Promote(ctx, req, choose)
	if err != nil {
		return err
	}
	var notice string
	bases := make([]Journey, len(batch))
	for i, road := range batch {
		// A view must not be able to mutate a retained DetourBase through its displayed route.
		bases[i] = selectionCopy(road.Route)
		if road.CapBound {
			notice = view.CandidateLimitNotice
			if strings.TrimSpace(notice) == "" || strings.IndexFunc(notice, unicode.IsNumber) >= 0 {
				return errors.New("candidate limit requires a nonempty, figure-free disclosure")
			}
		}
	}
	pools := make([]reviewPool, len(batch))
	originals := make([][]DetourCandidate, len(batch))
	alternatives, err := p.buildAlternatives(ctx, load, bases, func(ctx context.Context, i int, _ Journey) ([]Stop, error) {
		// A review can outlive the solve. Keep only this promotion, without
		// pinning the backing array and every other road until expiry.
		road := batch[i]
		base := DetourBase{planner: p, load: load, road: &road, selecting: true}
		candidates, err := evaluate(ctx, base)
		if err != nil {
			return nil, err
		}
		stops, err := base.admittedStops(candidates)
		if err == nil {
			pools[i], originals[i] = evaluatedReviewPool(base, candidates)
		}
		return stops, err
	})
	if err != nil {
		return err
	}
	value = rememberReviewValues(value)
	assessed, err := budget.assessWithFallback(ctx, alternatives, pools, originals, value)
	if err != nil {
		return err
	}
	result, err := p.currentOffers(ctx, load, assessed, value)
	if err != nil {
		return err
	}
	return view.showWithReview(ctx, result, notice, batch, pools, budget, value)
}

// Only surviving visits need copy. Even the same zone on another road
// can have a different approach. Prepare every notice before calling Show.
func (view RecommendationView) showOffers(ctx context.Context, result []Alternative, notice string, roads ...Promotion) error {
	return view.showWithReview(ctx, result, notice, roads, nil, timeBudget{}, nil)
}

func (view RecommendationView) showWithReview(ctx context.Context, result []Alternative, notice string, roads []Promotion, pools []reviewPool, budget timeBudget, value ZoneValue) error {
	presented := make([]PresentedAlternative, len(result))
	var review *reviewIndex
	for i, a := range result {
		promoted := promotedMapZones(a.Base, roads)
		report, err := view.present(a, promoted)
		if err != nil {
			return err
		}
		report.review = indexReview(a, pools)
		if r := report.review; r != nil {
			review = r
			r.bindTerms(ctx, a, roads, budget, value, promoted, view)
		}
		presented[i] = report
	}
	// Binding may have looked up additional singleton values on this load.
	if review != nil {
		b := review.base
		if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return view.Show(ctx, presented, notice)
}

func (view RecommendationView) present(a Alternative, promoted promotedZones) (PresentedAlternative, error) {
	stops := make([]PresentedStop, len(a.Stops))

	for j, s := range a.Stops {
		var notices []string
		if s.Uncertainty.StoppingUnverified {
			notices = append(notices, "We’re unsure whether you can stop here.")
		}
		if s.Uncertainty.UnmappedApproach {
			if strings.TrimSpace(view.UnmappedApproachNotice) == "" {
				return PresentedAlternative{}, errors.New("missing unmapped approach notice")
			}
			notices = append(notices, view.UnmappedApproachNotice)
		}
		if s.Uncertainty.IncompleteProfile {
			if strings.TrimSpace(view.IncompleteProfileNotice) == "" {
				return PresentedAlternative{}, errors.New("missing incomplete profile notice")
			}
			notices = append(notices, view.IncompleteProfileNotice)
		}
		stops[j] = PresentedStop{Stop: s, AccessNotices: notices, mapZones: promoted.forStop(s)}
	}
	return PresentedAlternative{
		JourneyTotal: a.JourneyTotal, Stretch: a.Stretch, Gain: a.Gain,
		Journey: a.Journey, Stops: stops, Base: a.Base,
	}, nil
}

// FR-084. Only positive access classifications from this exact road
// participate. Uncertainty notices are disclosure data, not a class.
func (b DetourBase) admittedStops(candidates []DetourCandidate) ([]Stop, error) {
	allowed := make(map[int32]bool, len(b.road.Zones))
	for _, z := range b.road.Zones {
		allowed[z.ID] = true
	}
	var stops []Stop
	for _, classified := range candidates {
		if classified.road != b.road {
			return nil, ErrNotCorresponding
		}
		c := classified.Candidate()
		if c.Class() != AccessDirectRoad && c.Class() != AccessParkAndWalk {
			continue
		}
		estimate, priced := c.Estimate()
		pos, identified := c.Position()
		s := estimate.Stop()
		if !priced || !identified || c.Restricted() || s.At != pos.At || s.Zone != c.zone.ID {
			return nil, errors.New("invalid classified stop")
		}
		for _, id := range s.ZoneIDs() {
			if !allowed[id] {
				return nil, errors.New("invalid, repeated or unpromoted classified stop")
			}
			delete(allowed, id)
		}
		stops = append(stops, s)
	}
	return stops, nil
}
