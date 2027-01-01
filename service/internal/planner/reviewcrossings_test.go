package planner

import (
	"context"
	"testing"
)

type reviewCrossingSource struct {
	roadSample
	load   AccessLoad
	extra  *Crossing
	reload bool
}

func (s *reviewCrossingSource) CurrentLoad(context.Context) (AccessLoad, error) {
	return s.load, nil
}

func (s *reviewCrossingSource) Crossings(ctx context.Context, edges []Edge) ([]Crossing, error) {
	hits, err := s.roadSample.Crossings(ctx, edges)
	if s.reload {
		s.load.ID++
	}
	if s.extra != nil && edges[0].WayID == 1 {
		hits = append(hits, *s.extra)
	}
	return hits, err
}

func TestPrivateEmptyReviewCrossings(t *testing.T) {
	ctx := t.Context()
	z := NewPrivateZoneReview(privateReviewFixture(t))
	for _, id := range []int32{1, 2, 3} {
		var err error
		z, _, err = z.Reject(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
	}
	b := z.index.base
	source := &reviewCrossingSource{roadSample: b.planner.markings.(roadSample), load: b.load}
	b.planner.markings = source
	for name, hit := range map[string]Crossing{
		"outside leg":   {Edge: 1, Kind: "way", OSMType: "w", OSMID: 1},
		"negative edge": {Edge: -1, Kind: "way", OSMType: "w", OSMID: 1},
		// stretches coalesces repeated features. Validate every observation first.
		"malformed duplicate": {Kind: "way", OSMType: "w", OSMID: 1, At: shops},
	} {
		source.extra = &hit
		if _, err := z.Report(ctx); err != ErrReviewStale {
			t.Errorf("%s: %v", name, err)
		}
	}
	source.extra = nil
	report, err := z.Report(ctx)
	checkPrivateEdit(t, z, report, err)
	source.reload = true
	if _, err := z.Report(ctx); err != ErrReviewStale {
		t.Fatal("load changed during empty report", err)
	}
}

func TestPrivateReviewEndRun(t *testing.T) {
	ctx := t.Context()
	b := privateReviewFixture(t).review.base
	source := b.planner.markings.(roadSample).AccessMarkings.(*tableFake)
	source.marked[3] = true
	source.barriers = map[int64][]int64{3: {90}}
	source.run = func([]Edge) (RunMeasure, error) {
		return RunMeasure{Entry: 1, Marked: 10, Least: 10}, nil
	}
	a := answer{edges: []Edge{
		{WayID: 3, Shape: []Point{home, shops}},
		{WayID: 2, Shape: []Point{shops, northBy(100)(shops)}},
	}}
	hits, err := source.Crossings(ctx, a.edges)
	if err != nil {
		t.Fatal(err)
	}
	a.crossings = hits
	if err := b.planner.checkRuns(ctx, &a, legEnds{fromEntered: true, toEntered: true}); err != nil || len(a.refused) != 0 {
		t.Fatal("expected admitted run", err)
	}
	leg := a.leg()
	if err := b.planner.recheckReviewLeg(ctx, leg); err != nil {
		t.Fatal("lost lawful run", err)
	}
	leg.admitted[0], leg.admitted[1] = leg.admitted[1], leg.admitted[0]
	if err := b.planner.recheckReviewLeg(ctx, leg); err != nil {
		t.Fatal("reordered lawful run", err)
	}
	source.barriers[3] = []int64{90, 91}
	if err := b.planner.recheckReviewLeg(ctx, leg); err != ErrReviewStale {
		t.Fatal("new barrier on previously admitted run", err)
	}
	source.barriers[3] = []int64{90}
	source.run = nil
	if err := b.planner.recheckReviewLeg(ctx, leg); err != ErrReviewStale {
		t.Fatal("lost least-run proof", err)
	}
}
