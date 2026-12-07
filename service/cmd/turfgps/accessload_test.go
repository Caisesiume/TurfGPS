package main

import (
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/accessload"
	"github.com/Caisesiume/TurfGPS/service/internal/config"
)

// TestTheLoaderRefusesWithoutAnExtractOrAStore: the loader subcommand loads
// nothing without both an extract named and a store to load into, or with a
// skip margin partly configured, and says which is wrong.
func TestTheLoaderRefusesWithoutAnExtractOrAStore(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		args []string
		env  map[string]string
		want string
	}{
		{args: nil, env: map[string]string{config.EnvDatabaseURL: "postgres://127.0.0.1:1/x"}, want: "usage"},
		{args: []string{"-extract", "x.osm.pbf", "extra"}, env: map[string]string{config.EnvDatabaseURL: "postgres://127.0.0.1:1/x"}, want: "usage"},
		{args: []string{"-extract", "x.osm.pbf"}, env: nil, want: config.EnvDatabaseURL},
		{args: []string{"-extract", "no-such-file.osm.pbf"}, env: map[string]string{config.EnvDatabaseURL: "postgres://127.0.0.1:1/x"}, want: "no-such-file"},
		// A skip margin without its origin is refused before the file is
		// read, so the refusal names the margin and not the missing file.
		{args: []string{"-extract", "no-such-file.osm.pbf"}, env: map[string]string{config.EnvDatabaseURL: "postgres://127.0.0.1:1/x", config.EnvAccessSkipMargin: "25"}, want: config.EnvAccessSkipMarginOrigin},
	} {
		err := loadAccessMarkings(tc.args, lookupOnly(tc.env))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("loadAccessMarkings(%v) gave %v, want a refusal naming %q", tc.args, err, tc.want)
		}
	}
}

// TestTheLoadSummaryCountsTheSkippedAreasByReason: the line the loader logs
// once a load is current carries the counts of areas and of ways skipped, in
// total and by reason, so an operator sees what the load left out (ADR-0009).
func TestTheLoadSummaryCountsTheSkippedAreasByReason(t *testing.T) {
	t.Parallel()

	got := skippedAttr("areas_skipped", map[accessload.SkipReason]int64{
		accessload.SkipMissingWay: 3, accessload.SkipRelationMember: 2, accessload.SkipNotDrawn: 1,
	}).String()

	if want := "areas_skipped=[total=6 missing_way=3 not_drawn=1 relation_member=2]"; got != want {
		t.Errorf("the summary's skipped areas are %s, want %s", got, want)
	}

	got = skippedAttr("ways_skipped", map[accessload.SkipReason]int64{accessload.SkipMissingNode: 2, accessload.SkipTooFewNodes: 1}).String()

	if want := "ways_skipped=[total=3 missing_node=2 too_few_nodes=1]"; got != want {
		t.Errorf("the summary's skipped ways are %s, want %s", got, want)
	}

	if got, want := skippedAttr("areas_skipped", nil).String(), "areas_skipped=[total=0]"; got != want {
		t.Errorf("the summary's skipped areas, none skipped, are %s, want %s", got, want)
	}
}
