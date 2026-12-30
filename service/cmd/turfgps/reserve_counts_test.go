package main

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestReserveCommitLog(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	defer slog.SetDefault(old)
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}})))
	m := &zoneReviewMap{sameWayParking: sameWayParking{parkingReportMap{highway: "service", marked: true}}, load: 1}
	h := reviewFixture(t, reportInputsWithMap(t, m).Planner, false, eastScreen, "120s")
	post := reviewPost(t, h, 1, reserveMedia)
	token := post("/recommendations", reviewSearch, 200).Review.Token
	logs.Reset()
	edit := func(rev int, change string, status int) {
		post("/recommendations/review", fmt.Sprintf(`{"token":%q,"revision":%d,"route":0,%s}`, token, rev, change), status)
	}
	const reject = `"action":"reject","zone":7`
	const accept = `"action":"accept","zone":8`
	edit(0, reject, 200)
	edit(0, reject, 409)
	edit(1, `"action":"undo"`, 200)
	edit(2, reject, 200)
	edit(3, `"action":"accept","zone":7`, 400)
	edit(3, accept, 200)
	edit(3, accept, 409)
	edit(4, `"action":"undo"`, 200)
	var events []string
	for line := range strings.SplitSeq(logs.String(), "\n") {
		if strings.Contains(line, "reserve") {
			events = append(events, line)
		}
	}
	const want = `level=INFO msg="reserve totals" proposals=1 accepts=0
level=INFO msg="reserve totals" proposals=2 accepts=0
level=INFO msg="reserve totals" proposals=2 accepts=1`
	if strings.Join(events, "\n") != want {
		t.Fatalf("unexpected reserve events (%d)", len(events))
	}
}
