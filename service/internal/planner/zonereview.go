package planner

import (
	"context"
	"errors"
	"maps"
	"math/big"
	"slices"
	"time"
)

var (
	ErrReviewChange = errors.New("invalid zone review change")
	ErrReviewStale  = errors.New("zone review can no longer be verified")
)

type reviewSelection struct {
	ids      []int32
	accepted map[int32]bool
	private  *privateReserveBinding
	excluded map[int32]bool
}

// ZoneReview is an immutable selection on one checked road. Only the
// preceding selection survives an edit, so undo cannot expose a history.
type ZoneReview struct {
	index              *reviewIndex
	selected           reviewSelection
	previous           *reviewSelection
	bound              ReserveBound
	pending            *privateReserveBinding
	reserve            int32 // Proposal ID only. Never part of the selection.
	removed, suggested int32
}

// NewZoneReview accepts only the original indexed presentation of verified
// visits. Keep IDs in visit order, never the view's mutable slices.
func NewZoneReview(a PresentedAlternative) *ZoneReview {
	return NewZoneReviewWithBound(a, ReserveBound{})
}

// NewZoneReviewWithBound enables server-only reserve checks after priced options run out.
func NewZoneReviewWithBound(a PresentedAlternative, bound ReserveBound) *ZoneReview {
	return newZoneReview(a, bound, false)
}

// NewPrivateZoneReview accepts only proved visits on the original warned drive.
func NewPrivateZoneReview(a PresentedAlternative) *ZoneReview {
	return NewPrivateZoneReviewWithBound(a, ReserveBound{})
}

// NewPrivateZoneReviewWithBound permits a single proved unpriced visit on the warned drive.
func NewPrivateZoneReviewWithBound(a PresentedAlternative, bound ReserveBound) *ZoneReview {
	return newZoneReview(a, bound, true)
}

// IsPrivate identifies a review bound to the exact warned drive.
func (z *ZoneReview) IsPrivate() bool {
	return z != nil && z.index != nil && z.index.terms != nil && z.index.terms.drive != nil
}

func newZoneReview(a PresentedAlternative, bound ReserveBound, private bool) *ZoneReview {
	r := a.review
	if r == nil || r.terms == nil || r.base.road == nil || len(a.Stops) == 0 || len(a.Stops) != len(r.terms.original) {
		return nil
	}
	if private != (r.terms.drive != nil) || !r.base.matchesReviewRoad(a.Base) || !r.base.matchesReviewRoad(a.Journey) || private != a.Base.hasReviewWarning() {
		return nil
	}
	if private {
		if a.Base.ZoneDataStale || a.Journey.ZoneDataStale || r.terms.staleCopy || r.base.road.Route.ZoneDataStale || r.terms.drive.route.ZoneDataStale {
			bound = ReserveBound{}
		}
		if _, ok := a.PrivateVisits(); !ok || a.Base.ordinary != r.terms.drive || len(a.Base.placed) != 0 {
			return nil
		}
		if _, err := a.MapZones(); err != nil {
			return nil
		}
	}
	ids := make([]int32, 0, len(r.shown))
	for i, s := range r.terms.original {
		if a.Stops[i].Stop != s {
			return nil
		}
		for _, id := range s.ZoneIDs() {
			member, priced := r.priced(id)
			_, eligible := r.terms.options[id]
			if !priced || !eligible || r.shown[id] != 1 || private && !r.privateOption(member, r.terms.zones) {
				return nil
			}
			if s.additional != nil {
				if r.terms.groups[id] != s || !r.matchesPrefix(id, s) {
					return nil
				}
			} else if member != s {
				return nil
			}
			ids = append(ids, id)
		}
	}
	var indexed []int32
	for _, id := range r.order {
		if r.shown[id] != 0 {
			indexed = append(indexed, id)
		}
	}
	if len(ids) != len(r.shown) || !slices.Equal(ids, indexed) {
		return nil
	}
	return &ZoneReview{index: r, bound: bound, selected: reviewSelection{ids: ids, excluded: make(map[int32]bool)}}
}

// Change reports the latest rejection and optional replacement.
func (z *ZoneReview) Change() (removed, suggested int32, canUndo bool) {
	if z == nil || z.previous == nil {
		return 0, 0, false
	}
	return z.removed, z.suggested, true
}

func (z *ZoneReview) check(ctx context.Context) error {
	if ctx == nil || z == nil || z.index == nil {
		return ErrReviewStale
	}
	return ctx.Err()
}

func reviewFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return ErrReviewStale
}

// VerifyPrivateSelection rechecks the warned drive and all selected visits.
// Skip is local to the browser. Leave the stored offer intact for edits.
func (z *ZoneReview) VerifyPrivateSelection(ctx context.Context) error {
	if !z.IsPrivate() {
		return ErrReviewChange
	}
	selection := *z
	selection.reserve, selection.pending = 0, nil
	report, err := selection.Report(ctx)
	if err != nil {
		return err
	}
	if _, ok := report.PrivateVisits(); !ok {
		return ErrReviewStale
	}
	return nil
}

// Report rebuilds just this selection, without comparisons to other roads.
func (z *ZoneReview) Report(ctx context.Context) (PresentedAlternative, error) {
	_, report, err := z.verified(ctx, make(reviewChecks))
	return report, err
}

func (z *ZoneReview) report(ctx context.Context, checked reviewChecks) (PresentedAlternative, error) {
	if err := z.check(ctx); err != nil {
		return PresentedAlternative{}, err
	}
	a, err := z.index.reviewReport(ctx, z.selected, z.bound, checked)
	if errors.Is(err, ErrReviewBudget) && len(z.selected.accepted) > 0 {
		return PresentedAlternative{}, err
	}
	if err != nil || ctx.Err() != nil {
		return PresentedAlternative{}, reviewFailure(ctx, err)
	}
	a.Gain, a.review = nil, nil
	return a, nil
}

// Reject keeps every other visit and tries the ranked replacements in
// order. If none fits the ceiling, the rejected stop alone is dropped.
func (z *ZoneReview) Reject(ctx context.Context, zoneID int32) (*ZoneReview, PresentedAlternative, error) {
	if err := z.check(ctx); err != nil {
		return nil, PresentedAlternative{}, err
	}
	checked := make(reviewChecks, len(z.selected.ids))
	current := make(map[int32]bool, len(z.selected.ids))
	next, retained, err := z.pricedRejection(ctx, zoneID, checked, current)
	if err != nil {
		return nil, PresentedAlternative{}, err
	}
	if next.suggested == 0 {
		next.reserve, err = next.firstReserve(ctx, current, retained)
		if err != nil {
			return nil, PresentedAlternative{}, err
		}
	}
	// Verify the entire result, including a drop to zero stops, before
	// releasing the successor. A static ranking grants no access.
	return next.verified(ctx, checked)
}

// Recheck the priced choices independently of reserve discovery. Consuming
// an existing private proposal must never search for another reserve.
func (z *ZoneReview) pricedRejection(ctx context.Context, zoneID int32, checked reviewChecks, current map[int32]bool) (*ZoneReview, time.Duration, error) {
	pos := slices.Index(z.selected.ids, zoneID)
	if pos < 0 {
		return nil, 0, ErrReviewChange
	}
	// The outgoing stop also has to be verifiable on this publication.
	_, err := z.report(ctx, checked)
	if err != nil {
		return nil, 0, err
	}

	for _, id := range z.selected.ids {
		current[id] = true
	}
	excluded := maps.Clone(z.selected.excluded)
	excluded[zoneID] = true
	order, err := z.index.reviewOrder(ctx, zoneID, current, excluded)
	if err != nil {
		return nil, 0, reviewFailure(ctx, err)
	}
	kept := z.selected.without(pos)
	kept.excluded = excluded
	retained, err := z.retainedTotal(ctx, kept.pricedIDs())
	if err != nil {
		return nil, 0, err
	}
	suggested, err := z.replacement(ctx, order, retained, len(kept.accepted))
	if err != nil {
		return nil, 0, err
	}
	if suggested != 0 {
		kept.ids = z.index.insertVisit(kept.ids, suggested)
	}
	previous := z.selected
	next := &ZoneReview{
		index: z.index, bound: z.bound, selected: kept,
		previous: &previous, removed: zoneID, suggested: suggested,
	}
	return next, retained, nil
}

func (z *ZoneReview) retainedTotal(ctx context.Context, ids []int32) (time.Duration, error) {
	r := z.index
	stops, err := r.reviewStops(ctx, ids)
	if err != nil {
		return 0, reviewFailure(ctx, err)
	}
	road := r.base.road.Route
	cost, err := r.terms.assess(ctx, Alternative{Base: road, Journey: road, Stops: stops})
	if err != nil {
		return 0, reviewFailure(ctx, err)
	}
	return cost.Total, nil
}

// The drive and other visits are fixed. Subtract their checked total
// once, so only the chosen candidate needs fresh access checks.
func (z *ZoneReview) replacement(ctx context.Context, order []int32, retained time.Duration, count int) (int32, error) {
	budget := z.index.terms.budget
	target := budget.visitAllowance(retained)
	ceiling := new(big.Rat).Sub(budget.ceiling, big.NewRat(int64(retained), 1))
	if count > 0 {
		ceiling.Sub(ceiling, new(big.Rat).Mul(big.NewRat(int64(z.bound.duration), 1), big.NewRat(int64(count), 1)))
	}
	var stretch int32
	for _, id := range order {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		s, ok := z.index.priced(id)
		if !ok {
			return 0, ErrReviewStale
		}
		price := big.NewRat(int64(s.Time), 1)
		if price.Cmp(ceiling) > 0 {
			continue
		}
		if price.Cmp(target) <= 0 {
			return id, nil
		}
		if stretch == 0 {
			stretch = id
		}
	}
	return stretch, nil
}

// Undo restores both the previous visits and their exclusion set.
func (z *ZoneReview) Undo(ctx context.Context) (*ZoneReview, PresentedAlternative, error) {
	if err := z.check(ctx); err != nil {
		return nil, PresentedAlternative{}, err
	}
	if z.previous == nil {
		return nil, PresentedAlternative{}, ErrReviewChange
	}
	checked := make(reviewChecks, len(z.selected.ids))
	if _, err := z.report(ctx, checked); err != nil {
		return nil, PresentedAlternative{}, err
	}
	restored := &ZoneReview{index: z.index, bound: z.bound, selected: *z.previous}
	return restored.verified(ctx, checked)
}

func (z *ZoneReview) verified(ctx context.Context, checked reviewChecks) (*ZoneReview, PresentedAlternative, error) {
	report, err := z.report(ctx, checked)
	if err != nil {
		return nil, PresentedAlternative{}, err
	}
	if err := z.checkTargets(ctx, checked, z.reserve); err != nil {
		return nil, PresentedAlternative{}, err
	}
	if len(checked) > 0 {
		b := z.index.base
		if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
			return nil, PresentedAlternative{}, reviewFailure(ctx, err)
		}
	}
	return z, report, nil
}

// ReviewTargetSource compares the original zone identities, names and
// coordinates with one committed view. Car stops have separate checks.
type ReviewTargetSource interface {
	ReviewTargetsCurrent(context.Context, []MapZone) (bool, error)
}

// The routing publication can stay the same when Turf moves a zone.
// Check the union of the old and new visits after assembling the edit.
// A feed insertion outside this set need not expire a review.
func (z *ZoneReview) checkTargets(ctx context.Context, checked reviewChecks, reserve int32) error {
	r := z.index
	source, ok := r.base.planner.zones.(ReviewTargetSource)
	if !ok {
		return ErrReviewStale
	}
	targets := make([]MapZone, 0, len(checked)+1)
	for id := range checked {
		targets = append(targets, r.terms.zones[id])
	}
	if reserve != 0 {
		targets = append(targets, r.terms.zones[reserve])
	}
	if len(targets) == 0 {
		return ctx.Err()
	}
	current, err := source.ReviewTargetsCurrent(ctx, targets)
	if err != nil || !current || ctx.Err() != nil {
		return reviewFailure(ctx, err)
	}
	return nil
}
