package planner

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func (view RecommendationView) showOffers(ctx context.Context, result []Alternative, notice string, roads ...Promotion) error {
	return view.showWithReview(ctx, result, notice, roads, nil, timeBudget{}, nil)
}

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
			evaluate := func(_ context.Context, base DetourBase) ([]DetourCandidate, error) {
				road := base.Promotion()
				evaluated++
				if len(road.Zones) == 0 {
					return nil, nil
				}
				if len(road.Zones) != 1 || road.Zones[0].ID != 7 {
					t.Fatal("unpromoted zone")
				}
				road.Route.Legs[0].Shape[0] = Point{}
				// The filtered road's approach must not require copy or
				// follow zone 7 onto another road.
				s := Stop{Zone: 7, At: shops, Time: time.Second}
				s.Uncertainty.UnmappedApproach = road.Route.Legs[0].Edges[0].WayID == 1
				return admittedFixture(base, []Stop{s}), nil
			}
			view := RecommendationView{CandidateLimitNotice: copyText, Show: func(_ context.Context, offers []PresentedAlternative, notice string) error {
				shown++
				if notice != tc.want || len(offers) == 0 {
					t.Fatalf("notice %q, offers %d", notice, len(offers))
				}
				for _, a := range offers {
					for _, s := range a.Stops {
						if len(s.AccessNotices) != 0 {
							t.Fatalf("unexpected access notices for zone %d: %q", s.Zone, s.AccessNotices)
						}
					}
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
		err := p.PresentRecommendations(t.Context(), req, firstZone, func(context.Context, DetourBase) ([]DetourCandidate, error) { return nil, nil }, nil, RecommendationView{
			CandidateLimitNotice: s,
			Show: func(context.Context, []PresentedAlternative, string) error {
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
			evaluate := func(_ context.Context, base DetourBase) ([]DetourCandidate, error) {
				road := base.Promotion()
				if len(road.Zones) == 0 {
					return nil, nil
				}
				road.Zones[0].ID = 8
				return admittedFixture(base, tc.stops), tc.err
			}
			err := p.PresentRecommendations(t.Context(), req, firstZone, evaluate, func(int32) (float64, error) { return 1, nil }, RecommendationView{
				CandidateLimitNotice: "fixture",
				Show: func(context.Context, []PresentedAlternative, string) error {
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

// #102 AC1 and AC2. These already admitted stops exercise disclosures.
func TestPresentRecommendationsAccessNotices(t *testing.T) {
	t.Parallel()
	const approach, profile, limit = " fixture A ", "fixture B", "fixture C"
	admitted := []Stop{
		{Zone: 7, At: shops, Time: time.Second, Uncertainty: AccessUncertainty{UnmappedApproach: true}},
		{Zone: 8, At: shops, Time: time.Second},
		{Zone: 9, At: shops, Time: time.Second, Uncertainty: AccessUncertainty{IncompleteProfile: true}},
		{Zone: 10, At: shops, Time: time.Second, Uncertainty: AccessUncertainty{UnmappedApproach: true, IncompleteProfile: true}},
	}
	want := [][]string{{approach}, nil, {profile}, {approach, profile}}
	zones := []corridor.Zone{{ID: 7}, {ID: 8}, {ID: 9}, {ID: 10}, {ID: 11}}
	choose := func(context.Context, Journey, []corridor.Zone, int) ([]int32, error) {
		return []int32{7, 8, 9, 10}, nil
	}
	p, req := presentationFixture(t, nil, zones, nil)
	setTestCap(t, p, len(admitted))
	evaluate := func(_ context.Context, base DetourBase) ([]DetourCandidate, error) {
		road := base.Promotion()
		if len(road.Zones) == 0 {
			return nil, nil
		}
		return admittedFixture(base, admitted), nil
	}
	shown := 0
	view := RecommendationView{
		CandidateLimitNotice:    limit,
		UnmappedApproachNotice:  approach,
		IncompleteProfileNotice: profile,
		Show: func(_ context.Context, offers []PresentedAlternative, notice string) error {
			shown++
			if notice != limit || len(offers) != 1 || len(offers[0].Stops) != len(admitted) {
				t.Fatalf("notice %q, offers %+v", notice, offers)
			}
			for i, s := range offers[0].Stops {
				if s.Stop != admitted[i] || !slices.Equal(s.AccessNotices, want[i]) {
					t.Errorf("stop %d = %+v, want %+v with %q", i, s, admitted[i], want[i])
				}
			}
			return nil
		},
	}
	err := p.PresentRecommendations(t.Context(), req, choose, evaluate, func(int32) (float64, error) { return 1, nil }, view)
	if err != nil || shown != 1 {
		t.Fatalf("shown %d, err %v", shown, err)
	}
}

func TestPresentRecommendationsMissingAccessNotice(t *testing.T) {
	t.Parallel()
	for _, view := range []RecommendationView{
		{UnmappedApproachNotice: "fixture A", IncompleteProfileNotice: " \t"},
		{IncompleteProfileNotice: "fixture B"},
	} {
		p, req := presentationFixture(t, nil, []corridor.Zone{{ID: 7}}, nil)
		evaluate := func(_ context.Context, base DetourBase) ([]DetourCandidate, error) {
			road := base.Promotion()
			if len(road.Zones) == 0 {
				return nil, nil
			}
			return admittedFixture(base, []Stop{{Zone: 7, At: shops, Time: time.Second, Uncertainty: AccessUncertainty{
				UnmappedApproach: true, IncompleteProfile: true,
			}}}), nil
		}
		view.Show = func(context.Context, []PresentedAlternative, string) error {
			t.Fatal("presented a stop with incomplete disclosures")
			return nil
		}
		err := p.PresentRecommendations(t.Context(), req, firstZone, evaluate, func(int32) (float64, error) { return 1, nil }, view)
		if err == nil {
			t.Error("accepted missing access disclosure")
		}
	}
}

// These display fixtures start after classification. Production callers
// obtain opaque candidates only through DetourBase.ClassifyAccess.
func admittedFixture(b DetourBase, stops []Stop) []DetourCandidate {
	var out []DetourCandidate
	for _, s := range stops {
		c := ClassifiedCandidate{class: AccessDirectRoad, zone: corridor.Zone{ID: s.Zone}, position: StoppingPosition{At: s.At}, estimate: AccessEstimate{stop: s, confidence: "fixture"}}
		out = append(out, DetourCandidate{road: b.road, candidate: c})
	}
	return out
}
