package planner

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// CorridorPolicy holds the deployment's half-width bounds in metres and
// growth in metres per spare second (FR-063, RD-048).
type CorridorPolicy struct {
	floor, cap float64
	rate       *big.Rat
	origin     string
}

// ParseCorridor rejects bounds that collapse at the repository's precision.
func ParseCorridor(floor, cap, rate, origin string) (CorridorPolicy, error) {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return CorridorPolicy{}, errors.New("corridor settings require a documented origin")
	}
	low := positiveDecimal(strings.TrimSpace(floor))
	high := positiveDecimal(strings.TrimSpace(cap))
	growth := positiveDecimal(strings.TrimSpace(rate))
	if low == nil || high == nil || growth == nil {
		return CorridorPolicy{}, errors.New("corridor settings must be plain positive decimals")
	}
	lo, hi := queryMetres(low), queryMetres(high)
	if lo <= 0 || math.IsInf(hi, 1) || lo >= hi {
		return CorridorPolicy{}, errors.New("corridor requires a positive floor below a finite cap")
	}
	return CorridorPolicy{floor: lo, cap: hi, rate: growth, origin: origin}, nil
}

func positiveDecimal(s string) *big.Rat {
	if !plainDecimal.MatchString(s) {
		return nil
	}
	v, ok := new(big.Rat).SetString(s)
	if !ok || v.Sign() <= 0 {
		return nil
	}
	return v
}

// WithCorridor enables candidate lookup on a local copy implementing corridor.ZoneRepository.
func WithCorridor(policy CorridorPolicy) Option {
	return func(p *Planner) error {
		if policy.rate == nil {
			return errors.New("unconfigured corridor")
		}
		p.corridor = policy
		return nil
	}
}

// RouteCorridor is the union by zone ID over the separately queried legs.
// HalfWidthsMetres follows Route.Legs in visit order.
type RouteCorridor struct {
	Route            Journey
	HalfWidthsMetres []float64
	Zones            []corridor.Zone
}

// Corridors resolves FR-063 for every checked general route in GeneralRoutes
// order, against the same local copy that supplied the planning snapshot.
func (p *Planner) Corridors(ctx context.Context, req Request) ([]RouteCorridor, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.corridor.rate == nil {
		return nil, errors.New("unconfigured corridor")
	}
	repo, ok := p.zones.(corridor.ZoneRepository)
	if !ok {
		return nil, errors.New("zone copy cannot resolve corridors")
	}
	limit := positiveDecimal(req.AdditionalTimeLimit.seconds)
	if limit == nil {
		return nil, errors.New("missing or invalid additional-time limit")
	}
	roads, err := p.generalRoutes(ctx, req, roadsForStops)
	if err != nil {
		return nil, err
	}
	totals := make([]time.Duration, len(roads))
	fastest := time.Duration(math.MaxInt64)
	for i, road := range roads {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		totals[i], err = road.checkedDrivingTime()
		if err != nil {
			return nil, fmt.Errorf("timing route %d: %w", i, err)
		}
		fastest = min(fastest, totals[i])
	}

	out := make([]RouteCorridor, len(roads))
	for i, road := range roads {
		deviation := big.NewRat(int64(totals[i]-fastest), int64(time.Second))
		spare := new(big.Rat).Sub(limit, deviation)
		out[i], err = p.corridor.resolve(ctx, repo, road, totals[i], spare)
		if err != nil {
			return nil, fmt.Errorf("resolving route %d: %w", i, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Use each checked shape separately. Joining snaps at a waypoint would
// search along a segment the engine never returned.
func (c CorridorPolicy) resolve(ctx context.Context, repo corridor.ZoneRepository, road Journey, total time.Duration, spare *big.Rat) (RouteCorridor, error) {
	set := RouteCorridor{Route: road, HalfWidthsMetres: make([]float64, len(road.Legs))}
	seen := make(map[int32]bool)
	for i, leg := range road.Legs {
		if err := ctx.Err(); err != nil {
			return RouteCorridor{}, err
		}
		width := c.halfWidth(spare, leg.Duration, total)
		set.HalfWidthsMetres[i] = width

		shape := make([]corridor.Point, len(leg.Shape))
		for k, pt := range leg.Shape {
			shape[k] = corridor.Point(pt)
		}
		zones, err := corridor.Resolve(ctx, repo, shape, width)
		if err != nil {
			return RouteCorridor{}, fmt.Errorf("leg %d: %w", i, err)
		}
		for _, z := range zones {
			if !seen[z.ID] {
				set.Zones = append(set.Zones, z)
				seen[z.ID] = true
			}
		}
	}
	return set, nil
}

// CalculationSpecification.md § Bounding the candidate set and
// SPECIFICATION.md § Journeys with several legs. A leg with no driving
// time has no weight, even when every duration is zero.
func (c CorridorPolicy) halfWidth(spare *big.Rat, leg, total time.Duration) float64 {
	if leg == 0 || spare.Sign() <= 0 {
		return c.floor
	}
	share := big.NewRat(int64(leg), int64(total))
	share.Mul(share, spare)
	metres := new(big.Rat).Mul(share, c.rate)
	return max(c.floor, min(c.cap, queryMetres(metres)))
}

// The repository accepts float64 metres. Round towards zero when
// nearest would include a point beyond the exact decimal boundary.
// An overflow here is caught by the cap or refused at configuration.
func queryMetres(v *big.Rat) float64 {
	f, exact := v.Float64()
	if !exact && !math.IsInf(f, 1) && new(big.Rat).SetFloat64(f).Cmp(v) > 0 {
		return math.Nextafter(f, 0)
	}
	return f
}
