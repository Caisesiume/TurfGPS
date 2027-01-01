package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const factsAccept = "application/vnd.turfgps.zone-facts+json"
const factsJourney = `{"origin":{"latitude":57,"longitude":11},"intermediates":[{"latitude":57,"longitude":11.004}],"destination":{"latitude":57,"longitude":11.008},"additional_time_seconds":180}`
const visitFacts = `{"takeoverPoints":117,"pointsPerHour":0,"typeId":3,"additionalTimeSeconds":"60.000000001"}`
const publicFacts = `{"takeoverPoints":0,"pointsPerHour":6,"additionalTimeSeconds":"60"}`

func checkFacts(t *testing.T, body string, want map[int]string) string {
	t.Helper()
	var result struct {
		Review    wireReview
		RouteInfo []struct {
			Map struct {
				Zones []struct {
					ID    int
					Facts json.RawMessage
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(body), &result); err != nil || len(result.RouteInfo) != 1 || len(result.RouteInfo[0].Map.Zones) != len(want) {
		t.Fatal(body)
	}
	for _, z := range result.RouteInfo[0].Map.Zones {
		if expected, ok := want[z.ID]; !ok || string(z.Facts) != expected {
			t.Fatalf("zone %d facts %s, expected %s: %s", z.ID, z.Facts, expected, body)
		}
	}
	return result.Review.Token
}

func TestZoneFactsHTTP(t *testing.T) {
	for _, tc := range []struct {
		name, extra, journey, media string
		private                     bool
	}{
		{"ordinary", "", factsJourney, "application/json", false},
		{"placed", "", strings.Replace(factsJourney, `"intermediates":[{"latitude":57,"longitude":11.004}]`, `"placed_stops":[{"after":0,"at":{"latitude":57,"longitude":11.004},"access_confirmed_at":{"latitude":57,"longitude":11.004}}]`, 1), "application/json", false},
		{"private", ", " + privateVisitsMedia + ", " + privateReviewMedia, factsJourney, privateReviewMedia, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := visitHandler(t, visitRoad{zoneCopy: zoneCopy{held: true}, mixed: true, unmarked: !tc.private, withFacts: true}, true, time.Minute)
			const plan = "/recommendations"
			base := editAccept + tc.extra
			opt := base + ", " + factsAccept
			both := map[int]string{7: visitFacts, 8: publicFacts}
			if tc.private {
				readOnly := mapAccept + ", " + privateVisitsMedia + ", " + factsAccept
				body := privatePost(t, h, plan, readOnly, tc.journey, 200, privateVisitsMedia)
				if checkFacts(t, body, both) != "" || strings.Contains(body, `"review"`) {
					t.Fatal("unexpected private review")
				}
			}
			token := checkFacts(t, privatePost(t, h, plan, opt, tc.journey, 200, tc.media), both)
			edit := func(rev int, accept, action string, status int) string {
				typ := tc.media
				if status >= 400 {
					typ = ""
				}
				return privatePost(t, h, plan+"/review", accept, fmt.Sprintf(`{"token":"%s","revision":%d,"route":0,%s}`, token, rev, action), status, typ)
			}
			const reject = `"action":"reject","zone":7`
			if tc.private {
				edit(0, base, `"action":"verify"`, 400)
				edit(0, opt, `"action":"verify"`, 204)
			}
			edit(0, base, reject, 400)
			checkFacts(t, edit(0, opt, reject, 200), map[int]string{8: publicFacts})
			edit(0, opt, reject, 409)
			checkFacts(t, edit(1, opt, `"action":"undo"`, 200), both)
		})
	}
}

func TestZoneFactsNegotiation(t *testing.T) {
	if encodeZoneFacts(planner.MapZone{ID: 7}) != nil {
		t.Fatal("invented facts for missing metadata")
	}
	h := visitHandler(t, visitRoad{zoneCopy: zoneCopy{held: true}, mixed: true, unmarked: true, withFacts: true}, false, time.Minute)
	post := func(accept string) string {
		return privatePost(t, h, "/recommendations", accept, factsJourney, 200, "application/json")
	}
	legacy := post(mapAccept)
	if strings.Contains(legacy, `"facts"`) || post(factsAccept) != post("application/json") {
		t.Fatal("unexpected opt-in")
	}
	for _, extra := range []string{"*/*", factsAccept + ";q=0", factsAccept + ";x=1"} {
		if post(mapAccept+", "+extra) != legacy {
			t.Fatal(extra)
		}
	}
	got := post(mapAccept + ", " + factsAccept)
	checkFacts(t, got, map[int]string{7: visitFacts, 8: publicFacts})
	if strings.NewReplacer(`,"facts":`+visitFacts, "", `,"facts":`+publicFacts, "").Replace(got) != legacy {
		t.Fatal("legacy map changed")
	}
}

func TestZoneFactsReserve(t *testing.T) {
	bound, err := planner.NewReserveBound(90*time.Second, "synthetic visit")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	fresh := zoneCopy{held: true, observed: now, feed: &now, full: &now}
	h := visitHandler(t, visitRoad{zoneCopy: fresh, mixed: true, screened: 7, bound: bound, withFacts: true}, true, time.Minute)
	const opt = editAccept + ", " + privateVisitsMedia + ", " + privateReviewMedia + ", " + walkDistanceMedia + ", application/vnd.turfgps.reserve+json, " + factsAccept
	token := checkFacts(t, privatePost(t, h, "/recommendations", opt, factsJourney, 200, privateReviewMedia), map[int]string{8: publicFacts})
	for rev, action := range []string{`"action":"reject","zone":8`, `"action":"accept","zone":7`} {
		body := privatePost(t, h, "/recommendations/review", opt, fmt.Sprintf(`{"token":"%s","revision":%d,"route":0,%s}`, token, rev, action), 200, privateReviewMedia)
		if strings.Contains(body, `"facts"`) {
			t.Fatal(body)
		}
		if rev == 0 && !strings.Contains(body, `"reserve":{"zone":{"id":7,`) {
			t.Fatal(body)
		}
		if rev == 1 {
			checkFacts(t, body, map[int]string{7: ""})
		}
	}
}
