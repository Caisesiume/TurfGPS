package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestPrivateVerifySelection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		bound, err := planner.NewReserveBound(90*time.Second, "synthetic visit")
		if err != nil {
			t.Fatal(err)
		}
		var stale bool
		var moved int32
		road := visitRoad{zoneCopy: zoneCopy{held: true, observed: now, feed: &now, full: &now}, mixed: true, screened: 7, bound: bound, stale: &stale, moved: &moved}
		handler := visitHandler(t, road, true, time.Minute)

		const media = editAccept + ", " + privateVisitsMedia + ", " + privateReviewMedia + ", " + walkDistanceMedia + ", application/vnd.turfgps.reserve+json"
		const journey = `{"origin":{"latitude":57,"longitude":11},"intermediates":[{"latitude":57,"longitude":11.004}],"destination":{"latitude":57,"longitude":11.008},"additional_time_seconds":180}`
		start := privatePost(t, handler, "/recommendations", media, journey, 200, privateReviewMedia)
		var response struct{ Review wireReview }
		if err := json.Unmarshal([]byte(start), &response); err != nil {
			t.Fatal(err)
		}
		post := func(rev int, action string, status int) string {
			t.Helper()
			typ := ""
			if status < 400 {
				typ = privateReviewMedia
			}
			body := fmt.Sprintf(`{"token":"%s","revision":%d,"route":0,%s}`, response.Review.Token, rev, action)
			return privatePost(t, handler, "/recommendations/review", media, body, status, typ)
		}
		const verify = `"action":"verify"`
		const accept = `"action":"accept","zone":7`
		moved = 8
		post(0, verify, 410)
		moved = 0
		offer := post(0, `"action":"reject","zone":8`, 200)
		if !strings.Contains(offer, `"privateVisit":{"zone":7`) || !strings.Contains(offer, `"visits":[]`) {
			t.Fatal("expected an unselected reserve")
		}
		post(1, verify, 204)
		stale = true
		post(1, verify, 410)
		stale = false
		moved = 7
		post(1, verify, 204) // Skip is local.
		post(1, accept, 410)
		moved = 0
		post(1, accept, 200)
		post(1, verify, 409)
		moved = 7
		post(2, verify, 410)
		moved = 0
		time.Sleep(45 * time.Second)
		post(2, verify, 204)
		time.Sleep(16 * time.Second)
		post(2, verify, 410)
	})
}
