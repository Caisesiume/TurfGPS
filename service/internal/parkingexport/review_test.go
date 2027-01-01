package parkingexport

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestReadReview(t *testing.T) {
	version := Version{Load: 42, Extract: strings.Repeat("a", 64), Profile: "car", Tiles: "tiles", Partition: strings.Repeat("b", 64)}
	states := map[int]State{
		10: {Way: 91, Segment: 3, From: 12, To: 13, Lo: 1, Hi: 2, History: 7},
		2:  {Way: 91, Segment: 3, From: 12, To: 13, Lo: 1, Hi: 2, History: 8},
		3:  {Way: 91, Segment: 3, From: 13, To: 12, Lo: 0, Hi: 1, History: 9},
	}
	const atom = "91\t3\t12\t13\t1\t2\t"
	const evidence = "\ttest reviewer\tfixture:1"
	const entry = "entry\t" + atom + "7" + evidence
	const exit = "exit\t91\t3\t13\t12\t0\t1\t9" + evidence
	read := func(rows ...string) ([]Entry, error) {
		header := fmt.Sprintf("review-input-v1\t42\t%s\tcar\ttiles\t%s\t%d\n", version.Extract, version.Partition, len(rows))
		return ReadReview(strings.NewReader(header+strings.Join(rows, "\n")+"\n"), version, states)
	}
	got, err := read("exit\t"+atom+"7"+evidence, entry, exit, "entry\t"+atom+"8"+evidence)
	want := []Entry{{"entry", 2}, {"entry", 10}, {"exit", 3}, {"exit", 10}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("review = %v, %v, want %v", got, err, want)
	}

	for name, rows := range map[string][]string{
		"missing exit":         {entry},
		"missing entry":        {exit},
		"duplicate entry":      {entry, exit, "entry\t" + atom + "7\tother\tfixture:2"},
		"duplicate exit":       {entry, exit, exit},
		"unknown role":         {entry, exit, "both\t" + atom + "8" + evidence},
		"missing provenance":   {entry, exit, "entry\t" + atom + "8"},
		"blank reviewer":       {entry, exit, "entry\t" + atom + "8\t  \tfixture:2"},
		"empty reference":      {entry, exit, "entry\t" + atom + "8\ttest reviewer\t"},
		"control in reference": {entry, exit, "entry\t" + atom + "8\ttest reviewer\ta\x00b"},
		"extra field":          {entry, exit, "entry\t" + atom + "8" + evidence + "\textra"},
		"numeric alias":        {"entry\t" + atom + "07" + evidence, exit},
		"other history":        {"entry\t" + atom + "9" + evidence, exit},
		"other direction":      {"entry\t91\t3\t13\t12\t1\t2\t7" + evidence, exit},
		"other interval":       {"entry\t91\t3\t12\t13\t0\t1\t7" + evidence, exit},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := read(rows...); err == nil || got != nil {
				t.Fatalf("invalid review returned %v, %v", got, err)
			}
		})
	}
	states[11] = states[10]
	if got, err := read(entry, exit); err == nil || got != nil {
		t.Fatalf("ambiguous state returned %v, %v", got, err)
	}
}
