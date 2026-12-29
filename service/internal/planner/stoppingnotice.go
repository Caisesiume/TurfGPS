package planner

import (
	"context"
	"fmt"
)

type parkingNotices interface {
	RestrictedParking(context.Context, Point) (bool, AccessLoad, error)
	NoticePublication(context.Context) (AccessLoad, error)
}

// StoppingNotice checks a driver-selected point without routing or confirming
// access. A negative result says nothing about other reasons to show a notice.
func (p *Planner) StoppingNotice(ctx context.Context, at Point) (bool, error) {
	if p == nil || ctx == nil || !validPoint(at) {
		return false, ErrAccessUnchecked
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	source, ok := p.markings.(parkingNotices)
	if !ok {
		return false, ErrAccessUnchecked
	}

	notice, load, err := source.RestrictedParking(ctx, at)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrAccessUnchecked, err)
	}
	if load.ID <= 0 || load.SHA256 == "" {
		return false, ErrAccessUnchecked
	}
	if p.publication.ID != 0 && p.publication != load {
		return false, ErrExtractMismatch
	}
	current, err := source.NoticePublication(ctx)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrAccessUnchecked, err)
	}
	if current != load {
		return false, ErrExtractMismatch
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return notice, nil
}
