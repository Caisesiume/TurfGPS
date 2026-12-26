package planner

import (
	"context"
	"fmt"
	"slices"
)

// MappedApproach records an independently identified mapped walk in
// each direction, including the short sections beyond the router's trace.
type MappedApproach struct {
	Site             GroundSite
	Outbound, Return []WalkSpan
}

// Both lookups must use the same snapshot. No records means no proven
// continuation. Provider failures abort the evaluation.
type MappedWalkProvider interface {
	MappedApproaches(context.Context, GroundSite) ([]MappedApproach, error)
	CheckWalkTerrain(context.Context, GroundSite, []WalkSpan) (WalkTerrain, error)
}

func (checks AccessChecks) WithMappedApproaches(provider MappedWalkProvider) AccessChecks {
	if provider == nil {
		return checks.WithWalkTerrain(nil)
	}
	checks = checks.WithWalkTerrain(provider.CheckWalkTerrain)
	checks.approaches = provider
	return checks
}

// Match the entire routed core once, with extra geometry only at a
// missing endpoint. Never cut a loop out or replace a routed section.
func (a MappedApproach) extends(site GroundSite, core []WalkSpan) bool {
	path := a.Outbound
	if a.Site != site || len(core) == 0 || len(path) <= len(core) || len(path) != len(a.Return) {
		return false
	}
	at := site.Stop.At
	matches := 0
	for i, s := range path {
		if s.WayID <= 0 || s.From != at || !validPoint(s.To) || s.From == s.To || a.Return[len(path)-1-i] != (WalkSpan{s.WayID, s.To, s.From}) {
			return false
		}
		at = s.To
		if i+len(core) <= len(path) && slices.Equal(path[i:i+len(core)], core) {
			if (i == 0) != (core[0].From == site.Stop.At) || (i+len(core) == len(path)) != (core[len(core)-1].To == site.Target) {
				return false
			}
			matches++
		}
	}
	return at == site.Target && matches == 1
}

func (trace WalkTrace) withApproaches(ctx context.Context, site GroundSite, store PedestrianWaySource, provider MappedWalkProvider) (WalkTrace, error) {
	start, end := trace.Outbound.ends()
	if provider == nil || start == site.Stop.At && end == site.Target || !usableWays(trace.Ways) {
		return trace, nil
	}
	core := trace.retracedSpans()
	if len(core) == 0 {
		return trace, nil
	}
	options, err := provider.MappedApproaches(ctx, site)
	if err != nil {
		return WalkTrace{}, fmt.Errorf("%w: walking approaches: %w", ErrAccessUnchecked, err)
	}
	if err := ctx.Err(); err != nil {
		return WalkTrace{}, err
	}
	var selected *MappedApproach
	for i := range options {
		if options[i].extends(site, core) {
			if selected != nil {
				return trace, nil
			}
			selected = &options[i]
		}
	}
	if selected == nil {
		return trace, nil
	}
	// Recheck the complete walk in both directions. Keep the two original
	// engine responses untouched and use the extension only for validation.
	var full WalkTrace
	from, to := site.Stop.At, site.Target
	for i, spans := range [][]WalkSpan{selected.Outbound, selected.Return} {
		path := PedestrianPath{RequestedFrom: from, RequestedTo: to, Edges: make([]Edge, len(spans))}
		for j, s := range spans {
			path.Edges[j] = Edge{WayID: s.WayID, Shape: []Point{s.From, s.To}}
		}
		if i == 0 {
			full.Outbound = path
		} else {
			full.Return = path
		}
		from, to = to, from
	}
	for _, path := range []PedestrianPath{full.Outbound, full.Return} {
		ways, err := path.CheckWays(ctx, site.Load, store)
		if err != nil {
			return WalkTrace{}, err
		}
		full.Ways = append(full.Ways, ways...)
	}
	return full, nil
}
