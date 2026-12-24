package planner

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func presentationFixture(t *testing.T, sets ...[]corridor.Zone) (*Planner, Request) {
	t.Helper()
	p, req := promotionFixture(t, sets...)
	setTestCap(t, p, 1)
	if err := WithCeilingMultiplier(testMultiplier(t, "1"))(p); err != nil {
		t.Fatal(err)
	}
	return p, req
}

func firstZone(_ context.Context, _ Journey, zones []corridor.Zone, _ int) ([]int32, error) {
	return []int32{zones[0].ID}, nil
}

// #76 AC1 and AC2. The slowest road never survives the ceiling.
// Its recorded reduction still shaped the search for this journey.
func TestPresentRecommendations(t *testing.T) {
	t.Parallel()
	both := []corridor.Zone{{ID: 7}, {ID: 8}}
	one := both[:1]
	const copyText = "result shaped by a limit on how many candidate zones were examined"
	for _, tc := range []struct {
		name string
		sets [][]corridor.Zone
		want string
	}{
		{"none", [][]corridor.Zone{nil, one, nil}, ""},
		{"exact", [][]corridor.Zone{one, one, one}, ""},
		{"filtered road", [][]corridor.Zone{both, one, nil}, copyText},
		{"later road", [][]corridor.Zone{nil, both, nil}, copyText},
		{"several", [][]corridor.Zone{both, both, both}, copyText},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, req := presentationFixture(t, tc.sets...)
			evaluated, shown := 0, 0
			evaluate := func(_ context.Context, road Promotion) ([]Stop, error) {
				evaluated++
				if len(road.Zones) == 0 {
					return nil, nil
				}
				if len(road.Zones) != 1 || road.Zones[0].ID != 7 {
					t.Fatal("unpromoted zone")
				}
				road.Route.Legs[0].Shape[0] = Point{}
				return []Stop{{Zone: 7, At: shops, Time: time.Second}}, nil
			}
			view := RecommendationView{CandidateLimitNotice: copyText, Show: func(_ context.Context, offers []Alternative, notice string) error {
				shown++
				if notice != tc.want || len(offers) == 0 {
					t.Fatalf("notice %q, offers %d", notice, len(offers))
				}
				for _, a := range offers {
					if a.Base.Legs[0].Shape[0] != home || a.Base.Legs[0].Edges[0].WayID == 1 {
						t.Fatal("corrupt or over-budget road")
					}
				}
				return nil
			}}
			err := p.PresentRecommendations(t.Context(), req, firstZone, evaluate, func(int32) (float64, error) { return 1, nil }, view)
			if err != nil || shown != 1 || evaluated != len(tc.sets) {
				t.Fatalf("shown %d, evaluated %d, err %v", shown, evaluated, err)
			}
		})
	}
}

func TestPresentRecommendationsRejectsInvalidNotice(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"", "  ", "limit 123", "limit ٣"} {
		p, req := presentationFixture(t, nil, nil, []corridor.Zone{{ID: 7}, {ID: 8}})
		err := p.PresentRecommendations(t.Context(), req, firstZone, func(context.Context, Promotion) ([]Stop, error) { return nil, nil }, nil, RecommendationView{
			CandidateLimitNotice: s,
			Show: func(context.Context, []Alternative, string) error {
				t.Fatal("invalid disclosure presented")
				return nil
			},
		})
		if err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestPresentRecommendationsNoPartialResult(t *testing.T) {
	t.Parallel()
	failure := errors.New("evaluation failed")
	for _, tc := range []struct {
		name  string
		stops []Stop
		err   error
	}{
		{"evaluator", nil, failure},
		{"outside", []Stop{{Zone: 8, At: shops, Time: time.Second}}, nil},
		{"duplicate", []Stop{{Zone: 7, At: shops, Time: time.Second}, {Zone: 7, At: shops, Time: time.Second}}, nil},
		{"off road", []Stop{{Zone: 7, At: Point{}, Time: time.Second}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, req := presentationFixture(t, nil, nil, []corridor.Zone{{ID: 7}, {ID: 8}})
			evaluate := func(_ context.Context, road Promotion) ([]Stop, error) {
				if len(road.Zones) == 0 {
					return nil, nil
				}
				road.Zones[0].ID = 8
				return tc.stops, tc.err
			}
			err := p.PresentRecommendations(t.Context(), req, firstZone, evaluate, func(int32) (float64, error) { return 1, nil }, RecommendationView{
				CandidateLimitNotice: "fixture",
				Show: func(context.Context, []Alternative, string) error {
					t.Fatal("presented partial recommendations")
					return nil
				},
			})
			if errors.Is(err, ErrUnpricedStop) || err == nil || (tc.err != nil && !errors.Is(err, tc.err)) {
				t.Fatalf("err %v", err)
			}
		})
	}
}
