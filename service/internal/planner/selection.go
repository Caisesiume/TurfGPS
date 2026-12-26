package planner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// SelectCandidates orders a road's corridor for evaluation only. Promotion
// supplies distinct zones. No rank or distance establishes stop eligibility.
func (r AttributeRanking) SelectCandidates(ctx context.Context, route Journey, zones []corridor.Zone, count int) ([]int32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !r.Valid() || count <= 0 || count > len(zones) {
		return nil, errors.New("invalid candidate ranking or count")
	}

	// Configured weights are strictly decreasing, with ordinary below every attribute.
	type candidate struct {
		id       int32
		target   Point
		distance float64
	}
	groups := make(map[float64][]candidate)
	var weights []float64
	for _, z := range zones {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		w := r.ordinary
		if z.TypeID != nil {
			var ok bool
			w, ok = r.preferences[*z.TypeID]
			if !ok {
				return nil, fmt.Errorf("missing preference for zone type %d", *z.TypeID)
			}
		}
		if len(groups[w]) == 0 {
			weights = append(weights, w)
		}
		groups[w] = append(groups[w], candidate{id: z.ID, target: Point{Latitude: z.Latitude, Longitude: z.Longitude}})
	}
	slices.Sort(weights)
	ids := make([]int32, 0, count)
	for _, w := range slices.Backward(weights) {
		group := groups[w]
		if len(group) > 1 {
			for i := range group {
				d, err := routeProximity(ctx, route, group[i].target)
				if err != nil {
					return nil, err
				}
				if math.IsInf(d, 0) || math.IsNaN(d) {
					return nil, errors.New("missing route proximity")
				}
				group[i].distance = d
			}
			slices.SortFunc(group, func(a, b candidate) int {
				return cmp.Or(cmp.Compare(a.distance, b.distance), cmp.Compare(a.id, b.id))
			})
		}
		for _, c := range group[:min(len(group), count-len(ids))] {
			ids = append(ids, c.id)
		}
		if len(ids) == count {
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}
