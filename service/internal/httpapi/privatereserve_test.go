package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestPrivateReserveHTTP(t *testing.T) {
	const base = editAccept + ", " + privateVisitsMedia + ", " + privateReviewMedia
	const reserve = "application/vnd.turfgps.reserve+json"
	const full = base + ", " + walkDistanceMedia + ", " + reserve
	const journey = `{"origin":{"latitude":57,"longitude":11},"intermediates":[{"latitude":57,"longitude":11.004}],"destination":{"latitude":57,"longitude":11.008},"additional_time_seconds":180}`
	bound, err := planner.NewReserveBound(90*time.Second, "synthetic visit")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id, priced int32
		visit      string
	}{
		{7, 8, `{"zone":7,"leg":0,"vertex":2,"mark":0}`},
		{8, 7, `{"zone":8,"leg":1,"vertex":1,"mark":null}`},
	} {
		t.Run(fmt.Sprintf("reserve-%d", tc.id), func(t *testing.T) {
			var stale bool
			var barrierWay int64
			now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
			fresh := zoneCopy{held: true, observed: now, feed: &now, full: &now}
			road := visitRoad{zoneCopy: fresh, mixed: true, screened: tc.id, bound: bound, stale: &stale}
			road.barrierWay = &barrierWay
			handler := visitHandler(t, road, true, time.Minute)
			var token string
			begin := func() string {
				t.Helper()
				start := privatePost(t, handler, "/recommendations", base, journey, 200, privateReviewMedia)
				var response struct{ Review wireReview }
				if err := json.Unmarshal([]byte(start), &response); err != nil || response.Review.Reserve != nil {
					t.Fatal("invalid initial review", err)
				}
				token = response.Review.Token
				return start
			}
			edit := func(rev int, accept, action string, status int) string {
				t.Helper()
				typ := ""
				if status < 400 {
					typ = privateReviewMedia
				}
				body := fmt.Sprintf(`{"token":"%s","revision":%d,"route":0,%s}`, token, rev, action)
				return privatePost(t, handler, "/recommendations/review", accept, body, status, typ)
			}
			reject := fmt.Sprintf(`"action":"reject","zone":%d`, tc.priced)
			accept := fmt.Sprintf(`"action":"accept","zone":%d`, tc.id)
			const undo = `"action":"undo"`
			const verify = `"action":"verify"`
			for _, h := range []string{base + ", " + reserve, base + ", " + walkDistanceMedia} {
				begin()
				if strings.Contains(edit(0, h, reject, 200), `"reserve"`) {
					t.Fatal("disclosed without full negotiation")
				}
				edit(1, full, accept, 400)
				edit(1, base, verify, 204)
			}
			// A local decline sends no edit. Verification and Undo still see the priced selection.
			begin()
			edit(0, full, reject, 200)
			edit(1, base, verify, 204)
			restored := edit(1, base, undo, 200)
			if !strings.Contains(restored, fmt.Sprintf(`"zone":%d`, tc.priced)) || strings.Contains(restored, `"reserve"`) || strings.Contains(restored, `"additionalTimeRangeSeconds"`) {
				t.Fatal("declined proposal became selected")
			}
			edit(2, full, accept, 400)
			start := begin()
			edit(0, full, accept, 400)
			proposal := edit(0, full, reject, 200)
			if !strings.Contains(proposal, `"requiresWalk":false`) {
				t.Fatal("expected explicit requiresWalk=false on private proposal")
			}
			if !strings.Contains(proposal, `"privateVisit":`+tc.visit) || !strings.Contains(proposal, `"upperBoundSeconds":"90"`) || !strings.Contains(proposal, `"visits":[]`) {
				t.Fatal("missing private proposal")
			}
			edit(1, full, `"action":"accept","zone":99`, 400)
			edit(0, full, accept, 409)
			stale = true
			edit(1, full, accept, 410)
			stale = false
			for _, way := range []int64{9, 10} {
				barrierWay = way
				edit(1, full, accept, 410)
			}
			barrierWay = 0
			var downgraded []string
			for _, media := range []string{routeMedia, privateVisitsMedia, privateReviewMedia, "application/vnd.turfgps.review+json", walkDistanceMedia, reserve} {
				h := strings.Replace(full, media, media+";q=0", 1)
				downgraded = append(downgraded, h)
				edit(1, h, accept, 400)
			}
			accepted := edit(1, full, accept, 200)
			for _, part := range []string{`"visits":[` + tc.visit + `]`, `"reserve":{"coordinateBorderline":true,"stoppingUnverified":true,"upperBoundSeconds":"90"}`, `"additionalTimeRangeSeconds":{"lower":"0","upper":"90"}`} {
				if !strings.Contains(accepted, part) {
					t.Fatal("missing", part)
				}
			}
			remove := strings.Replace(accept, "accept", "reject", 1)
			for _, h := range downgraded {
				for _, action := range []string{remove, undo, verify} {
					edit(2, h, action, 400)
				}
			}
			edit(2, full, verify, 204)
			// A changed warning invalidates confirmation even when the only
			// selected visit is on the other, clear leg.
			for _, way := range []int64{9, 10} {
				barrierWay = way
				edit(2, full, verify, 410)
				edit(2, full, remove, 410)
				edit(2, full, undo, 410)
			}
			barrierWay = 0
			edit(2, full, verify, 204)
			back := edit(2, full, undo, 200)
			edit(3, full, accept, 400)
			edit(3, base, verify, 204)
			if tc.id == 7 {
				checkPrivateReplay(t, "../../../web/src/testdata/private-reserve.json", token, start, proposal, accepted, back)
			}
			begin()
			edit(0, full, reject, 200)
			edit(1, full, accept, 200)
			edit(2, full, remove, 200)
			edit(3, base, verify, 204)
			for _, h := range downgraded {
				edit(3, h, undo, 400)
			}
			for _, way := range []int64{9, 10} {
				barrierWay = way
				edit(3, full, undo, 410)
				edit(3, base, verify, 410)
			}
			barrierWay = 0
			if !strings.Contains(edit(3, full, undo, 200), `"visits":[`+tc.visit+`]`) {
				t.Fatal("Undo lost accepted visit")
			}
			for _, missing := range []string{"bound", "review", "freshness"} {
				incomplete := road
				switch missing {
				case "bound":
					incomplete.bound = planner.ReserveBound{}
				case "freshness":
					incomplete.zoneCopy = zoneCopy{held: true}
				case "review":
					incomplete.unreviewed = true
				}
				handler = visitHandler(t, incomplete, true, time.Minute)
				begin()
				if strings.Contains(edit(0, full, reject, 200), `"reserve"`) {
					t.Fatal("proposal without", missing)
				}
				edit(1, full, accept, 400)
			}
		})
	}
}
