package planner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"regexp"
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
		{JourneyTotal: math.MaxInt64, Stops: []Stop{{Zone: 7, Uncertainty: AccessUncertainty{IncompleteProfile: true}}}},
	}
	if err := view.showOffers(t.Context(), offers, ""); err != nil {
		t.Fatal(err)
	}
	totals := checkJourneyTotals(t, &buf, offers[0].JourneyTotal, offers[1].JourneyTotal)
	want := fmt.Sprintf(`{"routes":[[{"zone":7,"notices":["A","B"]},{"zone":8,"notices":[]}],[{"zone":7,"notices":["B"]}]],"routeInfo":[{"zoneDataStale":false,"stretch":false,"additionalTimeSeconds":%q},{"zoneDataStale":false,"stretch":false,"additionalTimeSeconds":%q}],"candidateLimitNotice":""}`, totals[0], totals[1])
	if buf.String() != want+"\n" {
		t.Fatal(buf.String())
	}
}

// FR-054. The road is unchanged, so every leg contributes its stop time.
func TestRankedJourneyTotal(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(54, 7))
	fixture, opt, limit := offerFixture(t, "1")
	rank := fixtureRanking(t, []int16{8, 9, 23, 22, 21, 16, 15, 14, 13, 6, 3})
	lengths := make(map[int]bool)
	for range 32 {
		req := randomJourneyRequest(r)
		if len(req.Intermediates) == 0 {
			continue
		}
		req.AdditionalTimeLimit = fixture.AdditionalTimeLimit
		ends := requiredLocations(req)[1:]
		lengths[len(ends)] = true
		engine := routeBatch{&network{}, func(from, to Point) []Route {
			return []Route{{Edges: []Edge{{WayID: 7, Shape: []Point{from, to}}}, Duration: limit}}
		}}
		p, _ := corridorPlanner(t, engine)
		if err := opt(p); err != nil {
			t.Fatal(err)
		}
		setTestCap(t, p, len(ends))
		sets := make([][]corridor.Zone, len(ends))
		stops := make([]Stop, len(ends))
		var want time.Duration
		for i, at := range ends {
			id := int32(i + 1)
			sets[i] = []corridor.Zone{{ID: id}}
			cost := someStopTime(r) % (limit / time.Duration(len(ends)))
			stops[i] = Stop{At: at, Zone: id, Time: cost}
			want += cost
		}
		p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: sets}
		evaluate := func(_ context.Context, b DetourBase) ([]DetourCandidate, error) {
			return admittedFixture(b, stops), nil
		}
		var buf bytes.Buffer
		if err := p.PresentRankedRecommendations(t.Context(), req, nil, evaluate, rank, RecommendationView{Show: WriteStopNotices(&buf)}); err != nil {
			t.Fatal(err)
		}
		checkJourneyTotals(t, &buf, want)
	}
	if len(lengths) <= 1 {
		t.Fatal("expected different multi-leg journey lengths")
	}
}

func TestJourneySavings(t *testing.T) {
	t.Parallel()
	req, _, drive := offerFixture(t, "1")
	budget, err := newTimeBudget(req.AdditionalTimeLimit, testMultiplier(t, "1"))
	if err != nil {
		t.Fatal(err)
	}
	stop, savedDrive := limitTimes()
	routes := tradeoffRoutes(t, stop)
	a := &routes[0]
	a.Base.Legs[0].Duration = drive + savedDrive
	a.Journey.Legs = slices.Clone(a.Base.Legs)
	a.Journey.Legs[0].Duration = drive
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
	want := stop - savedDrive
	if want >= 0 || want%time.Second == 0 {
		t.Fatal("fixture must yield fractional savings")
	}
	checkJourneyTotals(t, &buf, want)
}

func checkJourneyTotals(t *testing.T, buf *bytes.Buffer, want ...time.Duration) []string {
	t.Helper()
	var report struct {
		RouteInfo []struct{ AdditionalTimeSeconds string }
	}
	if err := json.Unmarshal(buf.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.RouteInfo) != len(want) {
		t.Fatalf("want %d totals, got %s", len(want), buf)
	}
	totals := make([]string, len(want))
	for i, info := range report.RouteInfo {
		totals[i] = info.AdditionalTimeSeconds
		checkJourneySeconds(t, totals[i], want[i])
	}
	return totals
}

var decimalSeconds = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]*[1-9])?$`)

func checkJourneySeconds(t *testing.T, got string, want time.Duration) {
	t.Helper()
	seconds, ok := new(big.Rat).SetString(got)
	if !decimalSeconds.MatchString(got) || (got[0] == '-') != (want < 0) || !ok || seconds.Cmp(big.NewRat(int64(want), int64(time.Second))) != 0 {
		t.Fatalf("want %v as exact decimal seconds, got %q", want, got)
	}
}
