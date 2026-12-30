package syncstore

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/Caisesiume/TurfGPS/service/internal/zonestore"
	"github.com/Caisesiume/TurfGPS/service/internal/zonesync"
)

// Minimal projections of zones-dump-2025-01-04.json and zones-dump-2026-08-03.json.
// Neither is a current v7 capture. Hill #7 in the mobile preview is fictional
// and absent from both. The feed envelopes and omission below are synthetic.
const (
	basar25   = `{"id":372,"name":"BasarZone","latitude":57.702533,"longitude":11.969041,"dateCreated":"2010-08-11T00:00:00+0000","totalTakeovers":22420,"takeoverPoints":95,"pointsPerHour":7,"region":{"id":132,"name":"Västra Götaland"}}`
	opera25   = `{"id":11452,"name":"GothOpera","latitude":57.711564,"longitude":11.96368,"dateCreated":"2012-09-23T06:16:13+0000","totalTakeovers":20987,"takeoverPoints":95,"pointsPerHour":7,"region":{"id":132,"name":"Västra Götaland"}}`
	basar26   = `{"id":372,"name":"BasarZone","latitude":57.702533,"longitude":11.969041,"dateCreated":"2010-08-11T00:00:00+0000","totalTakeovers":24159,"takeoverPoints":80,"pointsPerHour":8,"region":{"id":132,"name":"Västra Götaland"}}`
	opera26   = `{"id":11452,"name":"GothOpera","latitude":57.711322,"longitude":11.964261,"dateCreated":"2012-09-23T06:16:13+0000","totalTakeovers":22857,"takeoverPoints":80,"pointsPerHour":8,"region":{"id":132,"name":"Västra Götaland"}}`
	cricket26 = `{"id":787316,"name":"NotCricket","latitude":52.971668,"longitude":-2.17026,"dateCreated":"2026-05-09T13:38:21+0000","totalTakeovers":0,"takeoverPoints":185,"pointsPerHour":1,"region":{"id":208,"name":"West Midlands"}}`
)

type anchor struct {
	id       int32
	name     string
	lat, lon float64
}

var (
	basar      = anchor{372, "BasarZone", 57.702533, 11.969041}
	oldOpera   = anchor{11452, "GothOpera", 57.711564, 11.963680}
	movedOpera = anchor{11452, "GothOpera", 57.711322, 11.964261}
	cricket    = anchor{787316, "NotCricket", 52.971668, -2.170260}
)

const replayStamp = "2026-08-03T12:00:00+0000"

func replayItem(zone string) string {
	return `{"type":"zone","time":"` + replayStamp + `","zone":` + zone + `}`
}

func TestHistoricalControls(t *testing.T) {
	batch, err := zonesync.ParseZoneFeed([]byte("["+replayItem(opera26)+","+replayItem(cricket26)+"]"), time.Date(2026, 8, 4, 0, 0, 0, 0, time.UTC))
	if err != nil || len(batch.Zones) != 2 || len(batch.Refusals) != 0 || batch.Latest == nil {
		t.Fatalf("feed: %+v %v", batch, err)
	}
	for _, tc := range []struct {
		raw  string
		want anchor
	}{
		{basar25, basar}, {opera25, oldOpera}, {basar26, basar}, {opera26, movedOpera}, {cricket26, cricket},
	} {
		rows, err := zonesync.ParseAllZones([]byte("[" + tc.raw + "]"))
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s: %v, %v", tc.want.name, rows, err)
		}
		z := rows[0]
		if got := (anchor{z.ID, z.Name, z.Latitude, z.Longitude}); got != tc.want {
			t.Errorf("got %+v, want %+v", got, tc.want)
		}
	}
}

// Only the clock advances. Exercise the planner's actual stale marking using
// the two independent success stamps, without waiting on the database clock.
type replayRoad struct{ planner.ZoneSnapshot }

func (r replayRoad) Snapshot(context.Context) (planner.ZoneSnapshot, error) {
	return r.ZoneSnapshot, nil
}
func (replayRoad) Route(_ context.Context, a, b planner.Point, _ []planner.Point) (planner.Route, error) {
	return planner.Route{Edges: []planner.Edge{{WayID: 1, Shape: []planner.Point{a, b}}}}, nil
}
func (replayRoad) CurrentLoad(context.Context) (planner.AccessLoad, error) {
	return planner.AccessLoad{ID: 1, SHA256: "synthetic"}, nil
}
func (replayRoad) ExtractSHA256(context.Context) (string, error) { return "synthetic", nil }
func (replayRoad) Crossings(context.Context, []planner.Edge) ([]planner.Crossing, error) {
	return nil, nil
}
func (replayRoad) Run(context.Context, []planner.Edge) (planner.RunMeasure, error) {
	return planner.RunMeasure{}, planner.ErrNoLeastRun
}

func checkReplayAges(t *testing.T, s planner.ZoneSnapshot) {
	t.Helper()
	if !s.Held || s.FeedSuccess == nil || s.FullSyncSuccess == nil {
		t.Fatalf("missing provenance: %+v", s)
	}
	for _, tc := range []struct {
		name       string
		feed, full time.Duration
		limit      time.Time
	}{
		{"feed", time.Minute, time.Hour, s.FeedSuccess.Add(time.Minute)},
		{"full", time.Hour, time.Minute, s.FullSyncSuccess.Add(time.Minute)},
	} {
		for _, delta := range []time.Duration{0, time.Nanosecond} {
			s.ObservedAt = tc.limit.Add(delta)
			road := replayRoad{s}
			p, err := planner.New(road, road, road, road, planner.EndsWithin(1), planner.ZoneAgeBounds(tc.feed, tc.full))
			if err != nil {
				t.Fatal(err)
			}
			j, err := p.Plan(t.Context(), planner.Request{Origin: planner.Point{Latitude: 57}, Destination: planner.Point{Latitude: 57.001}})
			if err != nil || j.ZoneDataStale != (delta > 0) {
				t.Fatalf("%s bound + %v: stale=%v err=%v", tc.name, delta, j.ZoneDataStale, err)
			}
		}
	}
}
func TestHistoricalFreshness(t *testing.T) {
	feed := time.Unix(100, 0)
	full := feed.Add(-time.Second)
	checkReplayAges(t, planner.ZoneSnapshot{Held: true, FeedSuccess: &feed, FullSyncSuccess: &full})
}

// Make one monthly run due without sleeping or changing persistent timestamps.
// The scheduler still uses the real lock, runner, staging and run history.
type dueRefresh struct {
	*Store
	stop      context.CancelFunc
	result    zonesync.Result
	finishErr error
}

func (*dueRefresh) LastCompleted(context.Context) (time.Time, time.Time, error) {
	return time.Now(), time.Time{}, nil
}
func (*dueRefresh) SinceLastAttempt(context.Context) (time.Duration, bool, error) {
	return 0, false, nil
}
func (d *dueRefresh) FinishRun(ctx context.Context, id int64, result zonesync.Result) error {
	d.result = result
	d.finishErr = d.Store.FinishRun(ctx, id, result)
	d.stop()
	return d.finishErr
}

func replayRefresh(t *testing.T, store *Store, want zonesync.Outcome, records ...string) zonesync.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	d := &dueRefresh{Store: store, stop: cancel}
	scheduler, err := zonesync.NewScheduler(zonesync.Config{
		Store: d, Locker: store, Schedule: zonesync.Monthly{Location: time.UTC},
		Fetch: func(context.Context) ([]byte, int, error) {
			return []byte("[" + strings.Join(records, ",") + "]"), 200, nil
		},
		RetryInterval: time.Hour, FetchTimeout: time.Second, DatabaseTimeout: 10 * time.Second, MergeTimeout: 10 * time.Second,
		MinZoneRatio: 0.9, // floor(3 * 0.9) permits one omission in this tiny copy.
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = scheduler.Run(ctx); err != nil || d.finishErr != nil || d.result.Outcome != want {
		t.Fatalf("refresh: got %+v, want %s, scheduler=%v finish=%v", d.result, want, err, d.finishErr)
	}
	return d.result
}

// A short line at the control should find only that ID. A 2 m search also
// distinguishes the two GothOpera positions (about 44 m apart).
func checkCorridor(t *testing.T, r *zonestore.Reader, a anchor, present bool) {
	t.Helper()
	line := []corridor.Point{{Latitude: a.lat, Longitude: a.lon}, {Latitude: a.lat + 0.000001, Longitude: a.lon}}
	rows, err := r.ZonesInCorridor(t.Context(), line, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !present && len(rows) == 0 {
		return
	}
	if len(rows) != 1 || !present {
		t.Fatalf("corridor at %+v, want present=%v, got %+v", a, present, rows)
	}
	z := rows[0]
	if got := (anchor{z.ID, z.Name, z.Latitude, z.Longitude}); got != a {
		t.Fatalf("corridor got %+v want %+v", got, a)
	}
}

func TestHistoricalReplayPostGIS(t *testing.T) {
	pool, store := feedCopy(t)
	feedEmptiedAfter(t, pool)
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "TRUNCATE sync_run, zone_incoming"); err != nil {
			t.Error(err)
		}
	})
	ctx := t.Context()
	reader, err := zonestore.NewReader(pool)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func() planner.ZoneSnapshot {
		t.Helper()
		s, err := reader.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	check := func(a anchor) {
		t.Helper()
		var x, y float64
		var srid int
		if err := pool.QueryRow(ctx, `SELECT ST_X(geom::geometry), ST_Y(geom::geometry), ST_SRID(geom::geometry) FROM zone WHERE id=$1`, a.id).Scan(&x, &y, &srid); err != nil {
			t.Fatal(err)
		}
		if x != a.lon || y != a.lat || srid != 4326 {
			t.Fatalf("%+v stored as SRID %d (%f,%f)", a, srid, x, y)
		}
		checkCorridor(t, reader, a, true)
	}

	first := replayRefresh(t, store, zonesync.OutcomeOK, basar25, opera25)
	check(basar)
	check(oldOpera)
	checkCorridor(t, reader, movedOpera, false)
	checkCorridor(t, reader, anchor{372, "BasarZone", basar.lon, basar.lat}, false)
	before := snapshot()
	if before.FeedSuccess != nil || before.FullSyncSuccess == nil || !before.FullSyncSuccess.Equal(*first.CompletedAt) {
		t.Fatalf("initial stamps: %+v", before)
	}

	// New-zone polls cannot move held IDs. A move can lag until the next
	// successful monthly refresh, longer if that refresh fails.

	applied := poll(t, store, replayItem(opera26), replayItem(cricket26))
	if applied.Inserted != 1 || applied.Held != 1 {
		t.Fatalf("feed: %+v", applied)
	}
	check(cricket)
	check(oldOpera)
	checkCorridor(t, reader, movedOpera, false)
	afterFeed := snapshot()
	if afterFeed.FullSyncSuccess == nil || !afterFeed.FullSyncSuccess.Equal(*first.CompletedAt) {
		t.Fatalf("feed changed full stamp: %+v", afterFeed)
	}
	checkReplayAges(t, afterFeed)

	// Duplicate IDs reject the entire refresh, including the proposed move.
	replayRefresh(t, store, zonesync.OutcomeAssertionFailed, opera26, opera26, basar26)
	store, err = New(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	reader, err = zonestore.NewReader(pool)
	if err != nil {
		t.Fatal(err)
	}
	cursor, _, err := store.FeedCursor(ctx)
	if err != nil || cursor == nil || !cursor.Equal(time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("cursor on restart: %v %v", cursor, err)
	}
	restarted := snapshot()
	if restarted.FullSyncSuccess == nil || !restarted.FullSyncSuccess.Equal(*first.CompletedAt) || restarted.FeedSuccess == nil || !restarted.FeedSuccess.Equal(*afterFeed.FeedSuccess) {
		t.Fatalf("failed refresh or restart changed stamps: %+v", restarted)
	}
	check(oldOpera)
	check(cricket)

	last := replayRefresh(t, store, zonesync.OutcomeOK, basar26, opera26)
	if len(last.AbsentIDs) != 1 || last.AbsentIDs[0] != cricket.id {
		t.Fatalf("omissions: %v", last.AbsentIDs)
	}
	check(cricket)
	check(basar)
	check(movedOpera)
	checkCorridor(t, reader, oldOpera, false)
	final := snapshot()
	if final.FullSyncSuccess == nil || !final.FullSyncSuccess.Equal(*last.CompletedAt) || final.FeedSuccess == nil || !final.FeedSuccess.Equal(*afterFeed.FeedSuccess) {
		t.Fatalf("final stamps: %+v", final)
	}
	checkReplayAges(t, final)

	// One synthetic shared car stop for the two controls. The search radius
	// only selects rows for comparison and implies no parking or walking access.
	stop := corridor.Point{Latitude: 57.707, Longitude: 11.9666}
	rows, err := reader.ZonesInCorridor(ctx, []corridor.Point{stop, {Latitude: 57.70701, Longitude: 11.9666}}, 600)
	if err != nil || len(rows) != 2 {
		t.Fatalf("shared stop: %+v %v", rows, err)
	}
	want := map[int32]anchor{basar.id: basar, movedOpera.id: movedOpera}
	for _, z := range rows {
		if got := (anchor{z.ID, z.Name, z.Latitude, z.Longitude}); got != want[z.ID] {
			t.Fatalf("shared stop lost target: %+v", got)
		}
		delete(want, z.ID)
	}
}
