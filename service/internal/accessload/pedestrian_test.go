package accessload

import (
	"errors"
	"maps"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func TestWalkingBatch(t *testing.T) {
	t.Parallel()
	want := map[string]string{"highway": "path", "foot": "designated", "access": "no", "not:foot": "yes", " Foot :forward": "", "oneway:foot": "yes", "access:conditional": "private @ (wet)", "FOOT": "no"}
	tags := maps.Clone(want)
	tags["name"] = "omitted"
	tags["vehicle"] = "no"
	copied, calls := 0, 0
	b := roadBatch{copyRows: func(rows [][]any) (int64, error) {
		calls++
		if len(rows) > roadBatchSize {
			t.Fatal("unbounded copy")
		}
		for _, row := range rows {
			copied++
			if row[0] != int64(copied) || !maps.Equal(row[1].(map[string]string), want) {
				t.Fatalf("incomplete evidence %v", row)
			}
		}
		return int64(len(rows)), nil
	}}
	if err := b.addWalk(osmpbf.Way{ID: 99, Tags: map[string]string{"access": "private"}}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= roadBatchSize+1; i++ {
		if err := b.addWalk(osmpbf.Way{ID: int64(i), Tags: tags}); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.flush(); err != nil || calls != 2 || copied != roadBatchSize+1 || b.count != int64(copied) {
		t.Fatalf("calls=%d rows=%d count=%d err=%v", calls, copied, b.count, err)
	}
	for _, tags := range []map[string]string{{"highway": "path", "foot": "\xff"}, {"highway": "path", "\xff": "no"}} {
		if b.addWalk(osmpbf.Way{ID: 7, Tags: tags}) == nil {
			t.Fatal("accepted invalid UTF-8")
		}
	}
	failure := errors.New("copy failed")
	b.copyRows = func([][]any) (int64, error) { return 0, failure }
	if err := b.addWalk(osmpbf.Way{ID: 1, Tags: tags}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(b.flush(), failure) {
		t.Fatal("swallowed copy failure")
	}
}
