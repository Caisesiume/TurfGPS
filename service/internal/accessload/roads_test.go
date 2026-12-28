package accessload

import (
	"errors"
	"maps"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func TestStoppingBatch(t *testing.T) {
	t.Parallel()
	want := map[string]string{"highway": "residential", "highway:conditional": "trunk @ (wet)", "maxspeed:forward": "30 mph", "maxspeed:backward": "50", "maxspeed:lanes": "", "expressway": "no", "motorroad:forward:conditional": "yes @ (wet)"}
	tags := maps.Clone(want)
	tags["name"] = "omitted"
	copied, calls := 0, 0
	b := roadBatch{copyRows: func(rows [][]any) (int64, error) {
		calls++
		if len(rows) > roadBatchSize {
			t.Fatal("unbounded copy")
		}
		for _, row := range rows {
			copied++
			if row[0] != int64(copied) || !maps.Equal(row[1].(map[string]string), want) {
				t.Fatalf("row %d: %+v", copied, row)
			}
		}
		return int64(len(rows)), nil
	}}
	for _, skip := range []map[string]string{{"highway": "service"}, {"maxspeed": "50"}} {
		if err := b.add(osmpbf.Way{Tags: skip}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= roadBatchSize+1; i++ {
		if err := b.add(osmpbf.Way{ID: int64(i), Tags: tags}); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 || len(b.rows) != 1 {
		t.Fatal("did not stream full batch")
	}
	if err := b.flush(); err != nil || calls != 2 || copied != roadBatchSize+1 || b.count != int64(copied) {
		t.Fatalf("calls %d copied %d read %d err %v", calls, copied, b.count, err)
	}
}

func TestStoppingBatchFailure(t *testing.T) {
	t.Parallel()
	for _, failure := range []error{nil, errors.New("copy failed")} {
		b := roadBatch{copyRows: func([][]any) (int64, error) { return 0, failure }}
		if err := b.add(osmpbf.Way{ID: 1, Tags: map[string]string{"highway": "trunk", "maxspeed": "50"}}); err != nil {
			t.Fatal(err)
		}
		if err := b.flush(); err == nil {
			t.Fatal("accepted failed or incomplete copy")
		}
	}
}

func TestServiceTagsStayOnTheirWay(t *testing.T) {
	t.Parallel()
	want := map[string]string{
		"highway": "service", "maxspeed": "40", "service": "parking_aisle",
		"parking:both": "no", "parking:left:restriction:conditional": "no_stopping @ (Mo-Fr)",
		"stopping": "", "amenity": "parking", "access": "customers",
		"motorcar:forward": "no", "motor_vehicle:conditional": "no @ (wet)", "vehicle": "private",
		"bridge": "yes", "bridge:structure": "beam", "tunnel": "", "covered": "no",
		"indoor": "yes", "location": "underground", "cutting": "yes", "embankment": "left",
		"layer": "-1", "level:forward": "1", "ele": "20",
	}
	in := maps.Clone(want)
	in["name"] = "omitted"
	ordinary := map[string]string{"highway": "service", "maxspeed": "40"}
	b := roadBatch{copyRows: func(rows [][]any) (int64, error) {
		if len(rows) != 2 || rows[0][0] != int64(1) || !maps.Equal(rows[0][1].(map[string]string), want) ||
			rows[1][0] != int64(2) || !maps.Equal(rows[1][1].(map[string]string), ordinary) {
			t.Fatalf("changed or misplaced service tags: %v", rows)
		}
		return int64(len(rows)), nil
	}}
	for i, tags := range []map[string]string{in, ordinary} {
		if err := b.add(osmpbf.Way{ID: int64(i + 1), Tags: tags}); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.flush(); err != nil {
		t.Fatal(err)
	}
}

func TestWalkLevelEvidence(t *testing.T) {
	t.Parallel()
	for _, highway := range []string{"footway", "service", "residential"} {
		want := map[string]string{
			"highway": highway, "foot:forward": "yes", "access": "no", "surface": "wood",
			"bridge": "yes", "bridge:structure": "beam", "tunnel": "", "covered": "no",
			"indoor": "yes", "location": "underground", "cutting": "yes", "embankment": "left",
			"layer": "?", "level::forward": "", "ele": "unknown",
		}
		input := maps.Clone(want)
		input["name"] = "omitted"
		b := roadBatch{}
		if err := b.addWalk(osmpbf.Way{ID: 1, Tags: input}); err != nil {
			t.Fatal(err)
		}
		if len(b.rows) != 1 || !maps.Equal(b.rows[0][1].(map[string]string), want) {
			t.Fatalf("%s pedestrian evidence %v", highway, b.rows)
		}
		input["layer"] = "\xff"
		if err := b.addWalk(osmpbf.Way{ID: 2, Tags: input}); err == nil {
			t.Fatal("invalid layer encoding accepted")
		}
	}
}

func TestWalkBridgeExtract(t *testing.T) {
	t.Parallel()
	b := roadBatch{}
	_, err := readFile("../valhalla/testdata/goteborg-inom-vallgraven.osm.pbf", nil, nil, func(w osmpbf.Way) error {
		if w.ID == 44500665 {
			return b.addWalk(w)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"highway": "footway", "bridge": "yes", "bridge:name": "Brunnsparksbron", "layer": "1", "surface": "wood"}
	if len(b.rows) != 1 || !maps.Equal(b.rows[0][1].(map[string]string), want) {
		t.Fatalf("Brunnsparksbron evidence %v", b.rows)
	}
}

func TestWalkSurfaceEvidence(t *testing.T) {
	t.Parallel()
	want := map[string]string{
		"highway": "footway", "surface": "asphalt", "surface:conditional": "gravel @ (wet)",
		"sidewalk:right:surface": "", " SURFACE ": "wood", "foot": "designated", "access": "no",
	}
	input := maps.Clone(want)
	input["name"] = "omitted"
	b := roadBatch{}
	if err := b.addWalk(osmpbf.Way{ID: 1, Tags: input}); err != nil {
		t.Fatal(err)
	}
	if got := b.rows[0][1].(map[string]string); !maps.Equal(got, want) {
		t.Fatalf("pedestrian evidence %v", got)
	}
	input["surface"] = "\xff"
	if err := b.addWalk(osmpbf.Way{ID: 2, Tags: input}); err == nil {
		t.Fatal("invalid surface encoding accepted")
	}
}

func TestStoppingEvidenceExtract(t *testing.T) {
	t.Parallel()
	var ramps, roads int
	b := roadBatch{copyRows: func(rows [][]any) (int64, error) {
		for _, row := range rows {
			tags := row[1].(map[string]string)
			switch tags["highway"] {
			case "trunk_link":
				ramps++
			case "residential":
				roads++
			}
		}
		return int64(len(rows)), nil
	}}
	if _, err := readFile("../valhalla/testdata/goteborg-inom-vallgraven.osm.pbf", nil, nil, b.add); err != nil {
		t.Fatal(err)
	}
	if err := b.flush(); err != nil || ramps == 0 || roads == 0 {
		t.Fatalf("ramps %d roads %d err %v", ramps, roads, err)
	}
	t.Logf("staged %d ways including %d ramps and %d residential ways", b.count, ramps, roads)
}
