package planner

import (
	"bytes"
	"testing"
)

func TestWriteStopNotices(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	view := RecommendationView{UnmappedApproachNotice: "A", IncompleteProfileNotice: "B", Show: WriteStopNotices(&buf)}
	offers := []Alternative{
		{Stops: []Stop{{Zone: 7, Uncertainty: AccessUncertainty{UnmappedApproach: true, IncompleteProfile: true}}, {Zone: 8}}},
		{Stops: []Stop{{Zone: 7, Uncertainty: AccessUncertainty{IncompleteProfile: true}}}},
	}
	if err := view.showOffers(t.Context(), offers, ""); err != nil {
		t.Fatal(err)
	}
	const want = `{"routes":[[{"zone":7,"notices":["A","B"]},{"zone":8,"notices":[]}],[{"zone":7,"notices":["B"]}]],"routeInfo":[{"zoneDataStale":false,"stretch":false},{"zoneDataStale":false,"stretch":false}],"candidateLimitNotice":""}`
	if buf.String() != want+"\n" {
		t.Fatal(buf.String())
	}
}
