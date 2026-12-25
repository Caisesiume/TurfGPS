package planner

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// WithPromotionCap configures the per-road bound on full evaluations
// (CalculationSpecification.md § Bounding the candidate set). No default.
func WithPromotionCap(count int, origin string) Option {
	return func(p *Planner) error {
		if count <= 0 || strings.TrimSpace(origin) == "" {
			return errors.New("promotion requires a positive cap and documented origin")
		}
		p.promotionCap = count
		p.promotionOrigin = strings.TrimSpace(origin)
		return nil
	}
}

// SelectCandidates names exactly count distinct IDs from this road's
// corridor. Its input is scratch space. Ranking by proximity and estimated
// value belongs to the caller. Database order is not a ranking.
type SelectCandidates func(ctx context.Context, route Journey, zones []corridor.Zone, count int) ([]int32, error)

// Promotion is the work admitted to full evaluation for one checked road.
// CapBound records an actual reduction on this road (FR-065).
type Promotion struct {
	halfWidths  []float64
	resolve     resolveStop
	direct      DirectTolerance
	stopping    StoppingRoadPolicy
	maximumWalk WalkingLimit
	Route       Journey
	Zones       []corridor.Zone
	CapBound    bool
}

// Promote applies FR-064 after each road's leg corridors have been united.
// Full evaluation should consume only these sets. Selection is required
// only where not all zones fit. Errors never yield a partial batch.
func (p *Planner) Promote(ctx context.Context, req Request, choose SelectCandidates) ([]Promotion, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.promotionCap <= 0 {
		return nil, errors.New("unconfigured promotion cap")
	}
	roads, err := p.Corridors(ctx, req)
	if err != nil {
		return nil, err
	}
	out := make([]Promotion, len(roads))
	for i, road := range roads {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		reduced := len(road.Zones) > p.promotionCap
		zones := road.Zones
		if reduced {
			zones, err = road.selectZones(ctx, p.promotionCap, choose)
			if err != nil {
				return nil, fmt.Errorf("promoting candidates on route %d: %w", i, err)
			}
		}
		out[i] = Promotion{
			resolve: p.resolveDrivingStop, maximumWalk: req.MaximumWalk, stopping: p.stopping, direct: p.direct,
			Route: road.Route, halfWidths: road.HalfWidthsMetres, Zones: zones, CapBound: reduced,
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r RouteCorridor) selectZones(ctx context.Context, n int, choose SelectCandidates) ([]corridor.Zone, error) {
	if choose == nil {
		return nil, errors.New("candidate selection required")
	}
	ids, err := choose(ctx, selectionCopy(r.Route), zoneCopyForSelection(r.Zones), n)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(ids) != n {
		return nil, fmt.Errorf("selector returned %d candidates, expected %d", len(ids), n)
	}
	// Index only the promoted IDs. Rebuild the result in selection order
	// using the original local records, even if the selector sorted its copy.
	positions := make(map[int32]int, n)
	for i, id := range ids {
		if _, exists := positions[id]; exists {
			return nil, errors.New("selector returned a duplicate zone")
		}
		positions[id] = i
	}
	selected := make([]corridor.Zone, n)
	for _, z := range r.Zones {
		if at, ok := positions[z.ID]; ok {
			selected[at] = z
			delete(positions, z.ID)
			if len(positions) == 0 {
				return selected, nil
			}
		}
	}
	return nil, errors.New("selector returned an out-of-corridor zone")
}

func zoneCopyForSelection(zones []corridor.Zone) []corridor.Zone {
	scratch := slices.Clone(zones)
	kinds := make([]int16, len(scratch))
	for i, z := range scratch {
		if z.TypeID != nil {
			kinds[i] = *z.TypeID
			scratch[i].TypeID = &kinds[i]
		}
	}
	return scratch
}
