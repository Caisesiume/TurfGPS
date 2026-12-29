package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"github.com/Caisesiume/TurfGPS/service/internal/accessload"
	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/zonestore"
)

// loadAccessMarkingsCommand is the argument that runs the executable as the
// access-marking loader (#255, `Architecture.md § Loading from the extract the
// tiles are built from`) rather than as the service:
//
//	TURFGPS_DATABASE_URL=postgres://… turfgps load-access-markings -extract /data/extract.osm.pbf
//
// The file must be the one the routing tiles are built from, in the same act;
// the planner plans nothing while the two record different files. It writes
// the feature tables and the load record in one transaction, so a failed load
// leaves the previous one current, or none. A load that skipped more features
// than its predecessor by more than TURFGPS_ACCESS_SKIP_MARGIN, or any load
// with a predecessor while the margin is unset, is not made current and fails
// (ADR-0009, the mass-skip guard); the predecessor is the current load, or,
// where none is, the load most recently made current (FR-145). It is a deliberate operator's act,
// never run by the service and never on a timer, as `DEPLOYMENT.md` describes
// the tile build. Apply migrations through 0014 in order before running it.
// Neither the service nor this command applies migrations. Even for the same
// extract, repeat the guarded file load to publish the RD-106 area run graph
// together with site memberships and shared parking nodes. The migrations
// alone cannot populate that evidence.
//
// IT IS A SUBCOMMAND, NOT A SECOND EXECUTABLE, so that starting the service on
// a clean host still takes exactly one file (`NFR-003` AC1,
// `build_test.go`). It runs before anything the service starts, and returns.
const loadAccessMarkingsCommand = "load-access-markings"

// loadAccessMarkings runs the loader. It logs the extract's SHA-256, the
// counts it wrote and the counts of areas and ways skipped by reason; of a
// feature it logs only the warning naming each skipped area or way by id
// (ADR-0009).
func loadAccessMarkings(args []string, lookup config.LookupFunc) error {
	flags := flag.NewFlagSet(loadAccessMarkingsCommand, flag.ContinueOnError)
	extract := flags.String("extract", "", "the .osm.pbf file the routing tiles are built from")

	if err := flags.Parse(args); err != nil {
		return err
	}

	if *extract == "" || flags.NArg() != 0 {
		return errors.New("usage: turfgps " + loadAccessMarkingsCommand + " -extract FILE")
	}

	databaseURL, ok := lookup(config.EnvDatabaseURL)
	if !ok || databaseURL == "" {
		return errors.New(config.EnvDatabaseURL + " is not set, so there is no store to load into")
	}

	margin, err := skipMargin(lookup)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if _, err := os.Stat(*extract); err != nil {
		return err
	}

	pool, err := zonestore.Open(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	rec, err := accessload.LoadFile(ctx, pool, *extract, margin, slog.Default())

	var jump *accessload.SkipJumpError
	if errors.As(err, &jump) && jump.Margin == nil {
		return fmt.Errorf("%w; %s and %s are not set, so no load goes current once any load has been made current", err, config.EnvAccessSkipMargin, config.EnvAccessSkipMarginOrigin)
	}

	if err != nil {
		return err
	}

	slog.Info("the access markings are loaded and current",
		"extract_sha256", rec.SHA256, "load", rec.ID,
		"stopping_ways", rec.StoppingWays,
		"pedestrian_ways", rec.PedestrianWays,
		"ways", rec.WayRows, "barriers", rec.BarrierRows, "areas", rec.AreaRows,
		"barrier_ways", rec.BarrierWayRows, "way_exits", rec.WayExitRows,
		"site_member_rows", rec.SiteMemberRows,
		skippedAttr("areas_skipped", rec.AreasSkipped), skippedAttr("ways_skipped", rec.WaysSkipped),
		skippedAttr("site_members_skipped", rec.SiteMembersSkipped))

	return nil
}

// skipMargin is the mass-skip guard's margin, nil where it is unset.
func skipMargin(lookup config.LookupFunc) (*accessload.SkipMargin, error) {
	c, err := config.LoadAccessSkipMargin(lookup)
	if err != nil || c == nil {
		return nil, err
	}

	return &accessload.SkipMargin{Count: c.Count, Origin: c.Origin}, nil
}

// skippedAttr is the load summary's count of the features of one table
// skipped, under name, in total and by reason, the reasons sorted, so an
// operator reads the skip counts beside the load (ADR-0009).
func skippedAttr(name string, counts map[accessload.SkipReason]int64) slog.Attr {
	var total int64

	attrs := []any{}

	for _, reason := range slices.Sorted(maps.Keys(counts)) {
		total += counts[reason]
		attrs = append(attrs, slog.Int64(string(reason), counts[reason]))
	}

	return slog.Group(name, append([]any{slog.Int64("total", total)}, attrs...)...)
}
