package planner

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// FR-084. One road also has the same uncertain zone as another. Nothing
// about the grade of its evidence can be a discount or an extra stop.
func TestUncertainCandidateNeverCompetes(t *testing.T) {
	t.Parallel()
	type outcome struct {
		offers  []PresentedAlternative
		scores  []tradeoffScore
		lookups []int32
	}
	run := func(extra bool) outcome {
		set := func(id int32) []corridor.Zone {
			zones := []corridor.Zone{{ID: id, Latitude: shops.Latitude, Longitude: shops.Longitude}}
			if extra {
				zones = append(zones, corridor.Zone{ID: 99, Latitude: shops.Latitude, Longitude: shops.Longitude})
			}
			return zones
		}
		p, req := presentationFixture(t, set(7), set(8), set(9))
		setTestCap(t, p, 2)
		p.stopping = testRoadPolicy(t)
		p.direct = testDirectTolerance(t)
		var result outcome
		var assessed int
		evaluate := func(ctx context.Context, b DetourBase) ([]DetourCandidate, error) {
			checks := fixtureChecks(t, map[int32]AccessClass{7: AccessDirectRoad, 8: AccessDirectRoad, 9: AccessDirectRoad, 99: AccessDirectRoad})
			validate := checks.Direct
			checks.Direct = func(ctx context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
				v, err := validate(ctx, z, pos)
				if z.ID == 99 {
					assessed++
					v.Terrain.KnownLevels = false
				}
				return v, err
			}
			checks.BasePrice = func(_ context.Context, z corridor.Zone, pos StoppingPosition, _ StoppingRoad, _ AccessClass) (Stop, error) {
				if z.ID == 99 {
					t.Fatal("uncertain candidate reached price")
				}
				return Stop{Zone: z.ID, At: pos.At, Time: time.Second}, nil
			}
			return b.ClassifyAccess(ctx, checks)
		}
		value := func(id int32) (float64, error) {
			if id == 99 {
				t.Fatal("uncertain candidate valued or scored")
			}
			result.lookups = append(result.lookups, id)
			return float64(id), nil
		}
		err := p.PresentRecommendations(t.Context(), req, nil, evaluate, value, RecommendationView{
			Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
				result.offers = offers
				for _, offer := range offers {
					a := Alternative{Journey: offer.Journey, Base: offer.Base}
					for _, s := range offer.Stops {
						a.Stops = append(a.Stops, s.Stop)
					}
					score, err := tradeoff(a, value)
					if err != nil {
						return err
					}
					result.scores = append(result.scores, score)
				}
				return nil
			}})
		if err != nil || len(result.scores) == 0 || len(result.lookups) == 0 || extra && assessed != 3 {
			t.Fatalf("incomplete comparison: %v, %d scores, %d assessed", err, len(result.scores), assessed)
		}
		return result
	}
	a, b := run(false), run(true)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("offers, order, cost or value changed: %v vs %v", a.scores, b.scores)
	}
}

func TestRefuseForeignClassification(t *testing.T) {
	t.Parallel()
	zones := []corridor.Zone{{ID: 7, Latitude: shops.Latitude, Longitude: shops.Longitude}}
	p, req := presentationFixture(t, zones, zones, zones)
	p.stopping = testRoadPolicy(t)
	p.direct = testDirectTolerance(t)
	var saved []DetourCandidate
	evaluate := func(ctx context.Context, b DetourBase) ([]DetourCandidate, error) {
		if saved == nil {
			var err error
			saved, err = b.ClassifyAccess(ctx, fixtureChecks(t, map[int32]AccessClass{7: AccessDirectRoad}))
			return saved, err
		}
		return saved, nil
	}
	err := p.PresentRecommendations(t.Context(), req, nil, evaluate, nil, RecommendationView{
		Show: func(context.Context, []PresentedAlternative, string) error {
			t.Fatal("borrowed classification")
			return nil
		},
	})
	if !errors.Is(err, ErrNotCorresponding) {
		t.Fatalf("got %v", err)
	}
}
