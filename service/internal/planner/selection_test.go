package planner

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestAttributeSelectionOrder(t *testing.T) {
	t.Parallel()
	order := []int16{9, 8, 23, 22, 21, 16, 15, 14, 13, 6, 3}
	route := Journey{Legs: []Leg{{Shape: []Point{{Longitude: -0.01}, {Longitude: 0.01}}}}}
	zones := []corridor.Zone{
		{ID: 1},
		{ID: 2, TypeID: new(int16(8)), Latitude: 0.003},
		{ID: 5, TypeID: new(int16(8)), Latitude: 0.001},
		{ID: 4, TypeID: new(int16(8)), Latitude: 0.001},
		{ID: 6, TypeID: new(int16(9)), Latitude: 0.004},
	}
	for _, want := range [][]int32{{6, 4}, {4, 5, 2, 6, 1}} {
		ranking := fixtureRanking(t, order)
		for range 2 {
			got, err := ranking.SelectCandidates(t.Context(), route, zones, len(want))
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("got %v, %v, want %v", got, err, want)
			}
			slices.Reverse(zones)
		}
		order[0], order[1] = order[1], order[0]
	}
}

func TestAttributeSelectionOnlyMeasuresRelevantTies(t *testing.T) {
	t.Parallel()
	ranking := fixtureRanking(t, []int16{9, 8, 23, 22, 21, 16, 15, 14, 13, 6, 3})
	zones := []corridor.Zone{{ID: 1}, {ID: 2}, {ID: 3, TypeID: new(int16(3))}}
	// No geometry is needed for a unique winner, even at the last attribute rank.
	got, err := ranking.SelectCandidates(t.Context(), Journey{}, zones, 1)
	if err != nil || !slices.Equal(got, []int32{3}) {
		t.Fatalf("unique winner: %v, %v", got, err)
	}
	if got, err := ranking.SelectCandidates(t.Context(), Journey{}, zones, 2); err == nil || got != nil {
		t.Fatalf("unresolved ordinary tie: %v, %v", got, err)
	}
	zones[0].TypeID = new(int16(99))
	if got, err := ranking.SelectCandidates(t.Context(), Journey{}, zones, 1); err == nil || got != nil {
		t.Fatalf("unknown type: %v, %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := ranking.SelectCandidates(ctx, Journey{}, zones, 1); !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("cancelled: %v, %v", got, err)
	}
}
