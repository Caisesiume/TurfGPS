package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestPrivateWalkReserveHTTP(t *testing.T) {
	const media = editAccept + ", " + privateVisitsMedia + ", " + privateReviewMedia + ", " + walkDistanceMedia + ", application/vnd.turfgps.reserve+json"
	const journey = `{"origin":{"latitude":57,"longitude":11},"intermediates":[{"latitude":57,"longitude":11.004}],"destination":{"latitude":57,"longitude":11.008},"additional_time_seconds":180}`
	bound, err := planner.NewReserveBound(90*time.Second, "synthetic visit")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	fresh := zoneCopy{held: true, observed: now, feed: &now, full: &now}
	road := visitRoad{zoneCopy: fresh, mixed: true, walkReserve: true, screened: 7, bound: bound}
	handler := visitHandler(t, road, true, time.Minute)
	start := privatePost(t, handler, "/recommendations", media, journey, 200, privateReviewMedia)
	var response struct{ Review wireReview }
	if err := json.Unmarshal([]byte(start), &response); err != nil || response.Review.Token == "" || response.Review.Reserve != nil {
		t.Fatal("invalid initial review", start)
	}
	token := response.Review.Token
	edit := func(revision int, action string) string {
		t.Helper()
		body := fmt.Sprintf(`{"token":"%s","revision":%d,"route":0,%s}`, token, revision, action)
		return privatePost(t, handler, "/recommendations/review", media, body, 200, privateReviewMedia)
	}
	proposal := edit(0, `"action":"reject","zone":8`)
	if !strings.Contains(proposal, `"requiresWalk":true`) {
		t.Fatal("expected explicit requiresWalk=true on private proposal")
	}
	// Unpriced reserves expose the paired paths without numeric distances.
	const walk = `"walk":{"outbound":[{"latitude":57,"longitude":11.002},{"latitude":57.00005,"longitude":11.002}],"return":[{"latitude":57.00005,"longitude":11.002},{"latitude":57,"longitude":11.002}]}`
	const visit = `{"zone":7,"leg":0,"vertex":2,"mark":0}`
	if !strings.Contains(proposal, `"additionalTimeSeconds":"0"`) ||
		!strings.Contains(proposal, walk) ||
		!strings.Contains(proposal, `"privateVisit":`+visit) ||
		!strings.Contains(proposal, `"upperBoundSeconds":"90"`) ||
		!strings.Contains(proposal, `"routes":[[]]`) {
		t.Fatal("missing walking offer", proposal)
	}
	accepted := edit(1, `"action":"accept","zone":7`)
	if !strings.Contains(accepted, walk) ||
		!strings.Contains(accepted, `"visits":[`+visit+`]`) ||
		!strings.Contains(accepted, `"additionalTimeRangeSeconds":{"lower":"0","upper":"90"}`) || strings.Contains(accepted, `"additionalTimeSeconds"`) {
		t.Fatal("invalid unpriced walking visit", accepted)
	}
	back := edit(2, `"action":"undo"`)
	if !strings.Contains(back, `"zones":[]`) ||
		!strings.Contains(back, `"visits":[]`) ||
		!strings.Contains(back, `"additionalTimeSeconds":"0"`) || strings.Contains(back, `"reserve"`) {
		t.Fatal("Undo retained walking visit", back)
	}
	checkPrivateReplay(t, "../../../web/src/testdata/private-walk-reserve.json", token, start, proposal, accepted, back)
}

func TestPrivateReserveRejectsWalkMismatch(t *testing.T) {
	path := []wirePoint{{Latitude: 57}, {Latitude: 57.00005}}
	for _, tc := range []struct {
		name     string
		required bool
		walk     *recommendationWalk
	}{
		{"missing walk", true, nil},
		{"unexpected walk", false, &recommendationWalk{Outbound: path, Return: path}},
		{"missing return", true, &recommendationWalk{Outbound: path}},
		{"missing outbound", true, &recommendationWalk{Return: path}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := wireReserve{Zone: recommendationZone{Walk: tc.walk}}
			if err := r.bindPrivateWalk(tc.required); err != errRouteMap || r.RequiresWalk != nil {
				t.Fatal("did not reject inconsistent walk evidence")
			}
		})
	}
}
