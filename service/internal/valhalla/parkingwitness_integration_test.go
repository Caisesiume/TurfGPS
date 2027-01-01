//go:build valhalla

package valhalla

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/parkingexport"
	"github.com/jackc/pgx/v5"
)

// The CI job mounts this exact tree into the only engine serving the test.
// Its extract stamp alone does not distinguish two different tile builds.
func parkingTileVersion(t *testing.T, dir string) string {
	t.Helper()
	digest := sha256.New()
	files := 0
	root := os.DirFS(dir)
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unexpected tile entry %s", path)
		}
		if filepath.Ext(path) != ".gph" {
			return nil
		}
		f, err := root.Open(path)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, readErr := io.Copy(h, f)
		if err := f.Close(); err != nil {
			return err
		}
		if readErr != nil {
			return readErr
		}
		fmt.Fprintf(digest, "%s\x00%x\n", path, h.Sum(nil))
		files++
		return nil
	})
	if err != nil || files == 0 {
		t.Fatalf("tile inventory: %d tiles, %v", files, err)
	}
	return fmt.Sprintf("%x", digest.Sum(nil))
}

func TestParkingTileVersion(t *testing.T) {
	dir := t.TempDir()
	write := func(name, value string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("1.gph", "roads")
	original := parkingTileVersion(t, dir)
	write("1.gph", "turns")
	changed := parkingTileVersion(t, dir)
	write("2.gph", "turns")
	if original == changed || changed == parkingTileVersion(t, dir) {
		t.Fatal("missed changed or additional routing tile")
	}
}

// The isolated source fixes every permitted successor except the one
// explicitly forbidden by relation 21. Exercise all eleven transitions.
// The two via-way histories are assigned from each original approach,
// never by stitching a departure from node 4 to a previous arrival.
func TestViaWayEngineWitnesses(t *testing.T) {
	ways, points, extract := checkedHistorySource(t, requiredEnv(t, "TURFGPS_TEST_ACT_FILE"))
	engine, err := New(engineUnderTest(t), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	record := requiredEnv(t, testTileRecordEnv)
	identity := engine.TileIdentity(record)
	db, err := pgx.Connect(t.Context(), requiredEnv(t, testDatabaseEnv))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close(t.Context()) }()
	version := func() parkingexport.Version {
		var load int64
		var sha string
		if err := db.QueryRow(t.Context(), "SELECT id, extract_sha256 FROM public.osm_extract_load WHERE current").Scan(&load, &sha); err != nil {
			t.Fatal(err)
		}
		got, err := identity.ExtractSHA256(t.Context())
		if err != nil || got != extract || sha != extract || load <= 0 {
			t.Fatalf("unmatched extract or build: %s %s %s %v", extract, got, sha, err)
		}
		tiles := parkingTileVersion(t, filepath.Join(filepath.Dir(record), "tiles"))
		return parkingexport.Version{Load: load, Extract: extract, Profile: costingCar, Tiles: tiles, Partition: "via-way-history-node4-v1"}
	}
	before := version()
	var paths [][]parkingexport.State
	for _, ends := range [][2]int64{{1, 9}, {2, 9}, {2, 7}} {
		start, end := historyBase+ends[0], historyBase+ends[1]
		route, err := engine.Route(t.Context(), points[start], points[end], nil)
		if err != nil {
			t.Fatalf("route %v: %v", ends, err)
		}
		path, err := DirectedPath(route.Edges, ways, points)
		if err != nil || len(path) < 2 || path[0].From != start || path[len(path)-1].To != end {
			t.Fatalf("unbound drive %v: %+v, %v", ends, route.Edges, err)
		}
		var walk []parkingexport.State
		for _, segment := range path {
			history := 1
			if path[0].Way == historyBase+11 && segment.Way == historyBase+13 {
				history = 2
			}
			walk = append(walk, parkingexport.State{Way: segment.Way, Segment: segment.Index, From: segment.From, To: segment.To, Hi: 1, History: history})
		}
		paths = append(paths, walk)
	}
	if before != version() {
		t.Fatal("map changed during witness collection")
	}
	// The independent source rows are shared with the planner's fixture.
	// Normalize checkout line endings only for this repository test vector.
	rows, err := os.ReadFile("testdata/via-way-engine.tsv")
	if err != nil {
		t.Fatal(err)
	}
	rows = bytes.ReplaceAll(rows, []byte("\r\n"), []byte("\n"))
	if fmt.Sprintf("%x", sha256.Sum256(rows)) != "7c37540a773a60a5f2bdc849f5e3f4cdce4bf333dca39f0c290f53767c26da4d" {
		t.Fatal("unexpected via-way source inventory")
	}
	header := fmt.Sprintf("engine-v1\t%d\t%s\t%s\t%s\t%s\t11\n", before.Load, before.Extract, before.Profile, before.Tiles, before.Partition)
	inventory := append([]byte(header), rows...)
	pin := sha256.Sum256(inventory)
	if err := parkingexport.CheckWitnesses(before, inventory, pin, paths); err != nil {
		t.Fatal(err)
	}
	if parkingexport.CheckWitnesses(before, inventory, pin, paths[:2]) == nil {
		t.Fatal("accepted a missing straight approach from way 12")
	}

	// The planner cannot import this adapter without a cycle. Hand the
	// checked continuous walks to its test in the same isolated CI job.
	if file, ok := os.LookupEnv("TURFGPS_TEST_PARKING_WALKS"); ok {
		data, err := json.Marshal(struct {
			Version parkingexport.Version
			Pin     [32]byte
			Paths   [][]parkingexport.State
		}{before, pin, paths})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
