package planner

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
)

// WalkSpan is one directed pair of adjacent routed vertices.
type WalkSpan struct {
	WayID    int64
	From, To Point
}

type WalkSample struct {
	Span    WalkSpan
	Ground  *GroundGrade
	Surface string
}

// GroundGrade is a trusted provider's independent ground-level evidence
// for one directed stretch in a specific map load (RD-104). Source names
// the evidence record. Raster observations must never populate this type.
// A nil height means no sample. Zero is a valid measured elevation.
type GroundGrade struct {
	Load                   AccessLoad
	Span                   WalkSpan
	Source                 string
	StartMetres, EndMetres *float64
}

// WalkTerrain covers the entire mapped path in BOTH directions, including
// surrounding features, gates and area access. CompleteProfile requires
// each span to represent a single grade and surface, including between
// vertices. Withhold it for unresolved changes within a span.
type WalkTerrain struct {
	Site                            GroundSite
	Drivable, Connected, AreasClear bool
	Structures                      StructureResult
	Barriers                        BarrierResult
	KnownSurface, CompleteProfile   bool
	Samples                         []WalkSample
}

// CheckWalkTerrain must report the site and ordered spans it actually
// examined. It receives the outbound sequence only after the independent
// return trace matches it in reverse. Failures abort the evaluation.
type CheckWalkTerrain func(context.Context, GroundSite, []WalkSpan) (WalkTerrain, error)

// WithWalkTerrain enables routed walks and the evidence provider together.
func (checks AccessChecks) WithWalkTerrain(check CheckWalkTerrain) AccessChecks {
	checks.approaches = nil
	checks.walkTerrain = check
	return checks.WithPedestrianRoutes()
}

type walkDistances interface {
	WalkingDistances(context.Context, AccessLoad, []WalkSpan) ([]float64, error)
}

// Compare each traversed way and segment, even when the router splits a
// way into different edges on the return. No tolerance bridges a gap.
func (t WalkTrace) retracedSpans() []WalkSpan {
	var path []WalkSpan
	for _, e := range t.Outbound.Edges {
		for i := 1; i < len(e.Shape); i++ {
			if e.Shape[i-1] == e.Shape[i] {
				return nil
			}
			path = append(path, WalkSpan{e.WayID, e.Shape[i-1], e.Shape[i]})
		}
	}
	remaining := len(path)
	for _, e := range t.Return.Edges {
		for i := 1; i < len(e.Shape); i++ {
			remaining--
			if remaining < 0 || path[remaining] != (WalkSpan{e.WayID, e.Shape[i], e.Shape[i-1]}) {
				return nil
			}
		}
	}
	if remaining != 0 {
		return nil
	}
	return path
}

func (b DetourBase) checkWalkProfile(ctx context.Context, v *AccessValidation, site GroundSite, trace WalkTrace, check CheckWalkTerrain) error {
	spans := trace.retracedSpans()
	if len(spans) == 0 {
		return nil
	}
	e, err := check(ctx, site, slices.Clone(spans))
	if err != nil {
		return fmt.Errorf("%w: walking terrain: %w", ErrAccessUnchecked, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.Site != site {
		return nil
	}
	// Shared endpoints do not identify a route. Even when heights are
	// unavailable the provider must identify every span it examined.
	samePath := slices.EqualFunc(spans, e.Samples, func(span WalkSpan, sample WalkSample) bool {
		return span == sample.Span
	})
	if samePath && (e.Barriers == BarrierBetween || e.Structures == LevelsSeparated) {
		v.Connection.Disconnected = true
		return nil
	}
	if len(e.Samples) == 0 {
		return nil
	}
	store, ok := b.planner.markings.(walkDistances)
	if !ok {
		return fmt.Errorf("%w: missing routed distance store", ErrAccessUnchecked)
	}
	lengths, err := store.WalkingDistances(ctx, site.Load, slices.Clone(spans))
	if err != nil {
		return fmt.Errorf("%w: walking distances: %w", ErrAccessUnchecked, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(lengths) != len(spans) {
		return fmt.Errorf("%w: incomplete walking distances", ErrAccessUnchecked)
	}

	// Keep known grades for the hard exclusion even when some other
	// evidence is missing. Incomplete profiles can never support pricing.
	bySpan := make(map[WalkSpan]float64, len(spans))
	for i, span := range spans {
		if !positiveFinite(lengths[i]) {
			return fmt.Errorf("%w: invalid walking distance", ErrAccessUnchecked)
		}
		bySpan[span] = lengths[i]
	}
	complete := e.CompleteProfile && samePath
	var profile []WalkSegment
	for i, s := range e.Samples {
		metres, known := bySpan[s.Span]
		g := s.Ground
		if !known || g == nil || g.Load != site.Load || g.Span != s.Span || strings.TrimSpace(g.Source) == "" ||
			g.StartMetres == nil || g.EndMetres == nil {
			complete = false
			continue
		}
		rise := *g.EndMetres - *g.StartMetres
		if math.IsNaN(rise) || math.IsInf(rise, 0) {
			complete = false
			continue
		}
		if complete && i > 0 && *e.Samples[i-1].Ground.EndMetres != *g.StartMetres {
			complete = false
		}
		if strings.TrimSpace(s.Surface) == "" {
			complete = false
		}
		profile = append(profile, WalkSegment{Metres: metres, RiseMetres: &rise, Surface: s.Surface})
	}
	v.Connection.Profile = profile
	if !complete || !e.Drivable || !e.Connected || !e.AreasClear || !e.KnownSurface || e.Barriers != BarriersClear || e.Structures != StructuresClear {
		return nil
	}
	v.Drivable = true
	v.Class = AccessParkAndWalk
	v.checkedWalk = &site
	v.path = trace.mapPath(site)
	if v.path != nil {
		// Only retain spans after both directions and the full ground profile passed.
		v.path.retraced = spans
	}
	v.Terrain = TerrainEvidence{
		MappedTerrain: true, KnownSurface: true, KnownBarriers: true,
		ClearStructures: true, KnownLevels: true, ConnectedPath: true,
		CompleteProfile: true, RoutedDistance: true,
	}
	return nil
}
