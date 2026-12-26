package planner

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestWriteStopNotices(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	view := RecommendationView{UnmappedApproachNotice: "A", IncompleteProfileNotice: "B", Show: WriteStopNotices(&buf)}
	offers := []Alternative{
		{Stops: []Stop{{Zone: 7, Uncertainty: AccessUncertainty{UnmappedApproach: true, IncompleteProfile: true}}, {Zone: 8}}},
		{JourneyTotal: 1<<63 - 1, Stops: []Stop{{Zone: 7, Uncertainty: AccessUncertainty{IncompleteProfile: true}}}},
	}
	if err := view.showOffers(t.Context(), offers, ""); err != nil {
		t.Fatal(err)
	}
	const want = `{"routes":[[{"zone":7,"notices":["A","B"]},{"zone":8,"notices":[]}],[{"zone":7,"notices":["B"]}]],"routeInfo":[{"zoneDataStale":false,"stretch":false,"additionalTimeSeconds":"0"},{"zoneDataStale":false,"stretch":false,"additionalTimeSeconds":"9223372036.854775807"}],"candidateLimitNotice":""}`
	if buf.String() != want+"\n" {
		t.Fatal(buf.String())
	}
}

// FR-054. Both legs contribute to the one total returned for a ranked journey.
func TestRankedJourneyTotal(t *testing.T) {
	t.Parallel()
	req, opt, _ := offerFixture(t, "1")
	req.Intermediates = []Point{shops}
	req.Destination = home
	engine := routeBatch{&network{}, func(from, to Point) []Route {
		return []Route{{Edges: lineOf(from, to, []int64{7}), Duration: time.Minute}}
	}}
	p, _ := corridorPlanner(t, engine)
	if err := opt(p); err != nil {
		t.Fatal(err)
	}
	setTestCap(t, p, 2)
	p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{{{ID: 7}}, {{ID: 8}}}}
	evaluate := func(_ context.Context, b DetourBase) ([]DetourCandidate, error) {
		return admittedFixture(b, []Stop{{At: shops, Zone: 7, Time: 10 * time.Second}, {At: home, Zone: 8, Time: 13500 * time.Millisecond}}), nil
	}
	rank := fixtureRanking(t, []int16{8, 9, 23, 22, 21, 16, 15, 14, 13, 6, 3})
	var buf bytes.Buffer
	if err := p.PresentRankedRecommendations(t.Context(), req, nil, evaluate, rank, RecommendationView{Show: WriteStopNotices(&buf)}); err != nil {
		t.Fatal(err)
	}
	checkJourneyTotal(t, &buf, "23.5")
}

func TestJourneySavings(t *testing.T) {
	t.Parallel()
	budget, err := newTimeBudget(testLimit(t, "37"), testMultiplier(t, "1"))
	if err != nil {
		t.Fatal(err)
	}
	routes := tradeoffRoutes(t, time.Second)
	a := &routes[0]
	a.Base.Legs[0].Duration = time.Minute
	a.Journey.Legs = slices.Clone(a.Base.Legs)
	a.Journey.Legs[0].Duration = 58*time.Second - time.Nanosecond
	assessed, err := budget.assess(t.Context(), routes)
	if err != nil {
		t.Fatal(err)
	}
	result, err := offers(t.Context(), assessed, valuedFrom(t, map[int32]float64{1: 1}))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	view := RecommendationView{Show: WriteStopNotices(&buf)}
	if err := view.showOffers(t.Context(), result, ""); err != nil {
		t.Fatal(err)
	}
	checkJourneyTotal(t, &buf, "-1.000000001")
}

func checkJourneyTotal(t *testing.T, buf *bytes.Buffer, want string) {
	t.Helper()
	var report struct {
		RouteInfo []struct{ AdditionalTimeSeconds string }
	}
	if err := json.Unmarshal(buf.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.RouteInfo) != 1 || report.RouteInfo[0].AdditionalTimeSeconds != want {
		t.Fatalf("want total %q, got %s", want, buf)
	}
}
