package planner

import (
	"context"
	"slices"
	"testing"
	"time"
)

type confidenceCopy struct{ ZoneSnapshot }

func (c confidenceCopy) Snapshot(context.Context) (ZoneSnapshot, error) {
	return c.ZoneSnapshot, nil
}

func TestSnapshotConfidenceDoesNotGuessAnOrder(t *testing.T) {
	now := time.Now()
	before, after := now.Add(-time.Nanosecond), now.Add(time.Nanosecond)
	recommendation := func(feed, full *time.Time) Alternative {
		s := ZoneSnapshot{ObservedAt: now, FeedSuccess: feed, FullSyncSuccess: full}
		return Alternative{Journey: Journey{snapshotConfidence: s.confidence()}}
	}
	reference := recommendation(&now, &before)
	for name, other := range map[string]Alternative{
		"equal":        reference,
		"missing feed": recommendation(nil, &now),
		"missing full": recommendation(&now, nil),
		"future feed":  recommendation(&after, &now),
		"future full":  recommendation(&now, &after),
		"mixed ages":   recommendation(&before, &now),
		"unrecorded":   {},
	} {
		if reference.LowerSnapshotConfidenceThan(other) || other.LowerSnapshotConfidenceThan(reference) {
			t.Errorf("%s unexpectedly ordered", name)
		}
	}
}

func TestRecommendationSnapshotConfidence(t *testing.T) {
	t.Parallel()
	req, opt, _ := offerFixture(t, "1")
	p := plannerOn(t, offerRoads(), &tableFake{}, opt, testZoneAgeBounds())
	now := time.Now()
	value := AttributePreferences{}.ZoneValue(map[int32]*int16{7: nil, 8: nil}, 1)
	stops := captureOnRoad(time.Second, time.Second)
	sample := func(feed, full time.Duration) Alternative {
		t.Helper()
		f, s := now.Add(-feed), now.Add(-full)
		p.zones = confidenceCopy{ZoneSnapshot{Held: true, ObservedAt: now, FeedSuccess: &f, FullSyncSuccess: &s}}
		got, err := p.Recommend(t.Context(), req, stops, value)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range got {
			if slices.Equal(a.Captured(), []int32{7}) && a.Journey.Legs[0].Edges[0].WayID == 7 {
				return a
			}
		}
		t.Fatal("missing recommendation for road and zone 7")
		return Alternative{}
	}
	// Sample the configured freshness intervals, including ages beyond both.
	for _, step := range []struct{ feed, full time.Duration }{
		{p.feedBound, p.fullSyncBound},
		{p.feedBound, 0},
		{0, p.fullSyncBound},
	} {
		var previous Alternative
		fell := false
		for i := 1; i <= 3; i++ {
			current := sample(step.feed*time.Duration(i)/2, step.full*time.Duration(i)/2)
			if i > 1 {
				if previous.LowerSnapshotConfidenceThan(current) {
					t.Fatalf("confidence rose at sample %d for %+v", i, step)
				}
				fell = fell || current.LowerSnapshotConfidenceThan(previous)
			}
			previous = current
		}
		if !fell {
			t.Errorf("confidence never fell across samples for %+v", step)
		}
	}
}
