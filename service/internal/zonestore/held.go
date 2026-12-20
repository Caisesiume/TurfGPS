package zonestore

import (
	"context"
	"fmt"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

var _ planner.ZoneCopy = (*Reader)(nil)

// One statement keeps presence, successful writes and the database clock
// together across a concurrent refresh. Only committed changes are visible.
// Empty subqueries yield NULL, including a copy filled by just one worker.
// Both workers stamp transaction start, conservatively including the write
// duration in the observed age.
const snapshotSQL = `
SELECT EXISTS (SELECT 1 FROM zone), statement_timestamp(),
       (SELECT completed_at FROM zone_feed_success),
       (SELECT max(completed_at) FROM sync_run WHERE outcome = 'ok')`

// Snapshot reports presence (#33) and provenance (#35) without waiting for a refresh.
func (r *Reader) Snapshot(ctx context.Context) (planner.ZoneSnapshot, error) {
	var s planner.ZoneSnapshot

	if err := r.pool.QueryRow(ctx, snapshotSQL).Scan(&s.Held, &s.ObservedAt, &s.FeedSuccess, &s.FullSyncSuccess); err != nil {
		return planner.ZoneSnapshot{}, fmt.Errorf("reading the zone copy: %w", err)
	}

	return s, nil
}
