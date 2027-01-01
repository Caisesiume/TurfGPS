package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

type parkingReviewRoad struct {
	visitRoad
	node  planner.ParkingNode
	named bool
}

func (r *parkingReviewRoad) StoppingWay(ctx context.Context, load planner.AccessLoad, id int64) (planner.StoppingWayEvidence, error) {
	w, err := r.visitRoad.StoppingWay(ctx, load, id)
	if id == visitWay(r.node.At) {
		w.ParkingNodes = []planner.ParkingNode{r.node}
	}
	return w, err
}

func (r *parkingReviewRoad) ParkingSite(_ context.Context, _ planner.AccessLoad, kind string, id int64) (bool, error) {
	if kind != "n" || id != r.node.ID {
		return false, fmt.Errorf("unexpected parking lookup %s/%d", kind, id)
	}
	return r.named, nil
}

func TestPrivateParkingReviewHTTP(t *testing.T) {
	const opt = editAccept + ", " + privateVisitsMedia + ", " + privateReviewMedia + ", " + walkDistanceMedia + ", application/vnd.turfgps.reserve+json"
	const journey = `{"origin":{"latitude":57,"longitude":11},"intermediates":[{"latitude":57,"longitude":11.004}],"destination":{"latitude":57,"longitude":11.008},"additional_time_seconds":%d}`
	const reject7 = `"action":"reject","zone":7`
	const reject8 = `"action":"reject","zone":8`
	const verify = `"action":"verify"`
	bound, err := planner.NewReserveBound(90*time.Second, "synthetic visit")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name            string
		budget          int
		screened        int32
		prepare, action string
	}{
		{"replacement", 60, 0, "", reject8},
		{"undo", 180, 0, reject7, `"action":"undo"`},
		{"accept", 180, 7, reject8, `"action":"accept","zone":7`},
		{"verify", 180, 0, "", verify},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
			fresh := zoneCopy{held: true, observed: now, feed: &now, full: &now}
			road := visitRoad{zoneCopy: fresh, mixed: true, screened: tc.screened, bound: bound}
			r := &parkingReviewRoad{visitRoad: road, node: planner.ParkingNode{ID: 777, At: visitAt, SiteChecked: true, Restriction: planner.NoRestrictionRecorded}}
			h := visitHandlerWithMarkings(t, road, r, true, time.Minute)

			read := func(body string, selected bool) wireReview {
				t.Helper()
				var out struct {
					Review    wireReview
					RouteInfo []struct{ Map recommendationMap }
				}
				if err := json.Unmarshal([]byte(body), &out); err != nil || len(out.RouteInfo) != 1 || out.RouteInfo[0].Map.PrivateAccess == nil {
					t.Fatal("missing private review", err)
				}
				found := false
				for _, v := range out.RouteInfo[0].Map.PrivateAccess.Visits {
					if v.Zone == 7 && v.Mark != nil && *v.Mark == 0 && v.Leg == 0 && v.Vertex == 2 {
						found = true
					}
				}
				if found != selected {
					t.Fatalf("expected warned visit 7 selected=%t", selected)
				}
				return out.Review
			}
			start := privatePost(t, h, "/recommendations", opt, fmt.Sprintf(journey, tc.budget), 200, privateReviewMedia)
			review := read(start, tc.prepare == reject7 || tc.action == verify)
			edit := func(action string, status int) string {
				t.Helper()
				typ := ""
				if status < 400 {
					typ = privateReviewMedia
				}
				body := fmt.Sprintf(`{"token":"%s","revision":%d,"route":0,%s}`, review.Token, review.Revision, action)
				return privatePost(t, h, "/recommendations/review", opt, body, status, typ)
			}
			if tc.prepare != "" {
				review = read(edit(tc.prepare, 200), false)
				if tc.screened != 0 && (review.Reserve == nil || review.Reserve.Zone.ID != 7) {
					t.Fatal("missing reserve")
				}
			}
			// Change each membership source alone, keeping the same token and revision.
			r.node.NamedByMarkedSite = true
			edit(tc.action, 410)
			r.node.NamedByMarkedSite = false
			r.named = true
			if tc.screened != 0 { // Pending reserves are outside Verify.
				edit(verify, 204)
			}
			edit(tc.action, 410)
			r.named = false
			if tc.action == verify {
				edit(verify, 204)
				return
			}
			after := read(edit(tc.action, 200), true)
			if tc.action == reject8 && after.Suggested != 7 {
				t.Fatal("missing replacement")
			}
		})
	}
}
