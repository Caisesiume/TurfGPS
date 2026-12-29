package accessload

import (
	"encoding/json"
	"maps"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func TestSharedParkingEvidence(t *testing.T) {
	t.Parallel()
	const id int64 = 9007199254740993
	b := roadBatch{}
	for _, n := range []osmpbf.Node{
		{ID: id, Latitude: 57.1234567, Longitude: 11.7654321, Tags: map[string]string{"amenity": "parking", "access": "yes"}},
		{ID: 2, Latitude: 57, Longitude: 11, Tags: map[string]string{"amenity": "parking", "access": "customers"}},
		{ID: 3, Latitude: 57, Longitude: 11, Tags: map[string]string{"amenity": "parking"}},
		{ID: 4, Tags: map[string]string{"amenity": "parking_space"}},
	} {
		if err := b.rememberParking(n); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.parking) != 3 {
		t.Fatalf("retained %v", b.parking)
	}
	tags := map[string]string{"highway": "residential", "maxspeed": "40", "parking:left:restriction": "", "stopping:conditional": "no", "layer": "1", "motorcar": "private", "barrier": "gate"}
	for _, w := range []osmpbf.Way{
		{ID: 1, Nodes: []int64{id, 4, 2, id}, Tags: tags},
		{ID: 2, Nodes: []int64{4}, Tags: tags},
		{ID: 3, Nodes: []int64{id}, Tags: map[string]string{"highway": "service"}},
		{ID: 4, Nodes: []int64{4}, Tags: map[string]string{"highway": "service"}},
		{ID: 5, Nodes: []int64{2}, Tags: map[string]string{"highway": "residential"}},
	} {
		if err := b.add(w); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.rows) != 4 || !maps.Equal(b.rows[0][1].(map[string]string), tags) {
		t.Fatalf("staged %v", b.rows)
	}
	// A later visit needs the parking veto even when this road lacks speed evidence.
	for i, highway := range []string{"service", "residential"} {
		row := b.rows[i+2]
		if row[0] != []int64{3, 5}[i] || !maps.Equal(row[1].(map[string]string), map[string]string{"highway": highway}) {
			t.Fatalf("speedless way: %v", row)
		}
	}
	for i, want := range []string{
		`[{"id":9007199254740993,"latitude":57.1234567,"longitude":11.7654321,"restricted":false},{"id":2,"latitude":57,"longitude":11,"restricted":true}]`,
		"[]",
		`[{"id":9007199254740993,"latitude":57.1234567,"longitude":11.7654321,"restricted":false}]`,
		`[{"id":2,"latitude":57,"longitude":11,"restricted":true}]`,
	} {
		got, err := json.Marshal(b.rows[i][2])
		if err != nil || string(got) != want {
			t.Fatalf("way %d: %s, %v", b.rows[i][0], got, err)
		}
	}
}

func TestParkingAcrossBatches(t *testing.T) {
	t.Parallel()
	const perWay = 128
	w := osmpbf.Way{Tags: map[string]string{"highway": "service", "maxspeed:forward": "30"}}
	copies := 0
	b := roadBatch{copyRows: func(rows [][]any) (int64, error) {
		copies++
		if len(rows)*perWay > maxRoadRefs {
			t.Fatal("parking references exceeded batch limit")
		}
		for _, row := range rows {
			points := row[2].([]parkingNode)
			if len(points) != perWay || points[0].ID != 1 || points[perWay-1].ID != perWay {
				t.Fatalf("lost shared parking evidence on way %v", row[0])
			}
		}
		return int64(len(rows)), nil
	}}
	for id := int64(1); id <= perWay; id++ {
		if err := b.rememberParking(osmpbf.Node{ID: id, Tags: map[string]string{"amenity": "parking"}}); err != nil {
			t.Fatal(err)
		}
		w.Nodes = append(w.Nodes, id)
	}
	for w.ID = 1; w.ID <= maxRoadRefs/perWay+1; w.ID++ {
		if err := b.add(w); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.flush(); err != nil || copies != 2 || b.parkingRefs != 0 {
		t.Fatalf("copies %d refs %d err %v", copies, b.parkingRefs, err)
	}
}

func TestParkingNodeConflicts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		key, value string
		restricted bool
	}{
		{"access", "yes", false}, {"motorcar:forward", "private", true}, {"access:conditional", "no @ (wet)", true},
		{"parking", "surface", false}, {"parking", "no", true}, {"parking:both:restriction", "no_stopping", true},
		{"stopping", "no", true}, {"barrier", "gate", true}, {"level", "", true}, {"not:amenity", "parking", true},
		{"restriction", "no_parking", true}, {"disused:amenity", "parking", true},
	} {
		b := roadBatch{}
		n := osmpbf.Node{ID: 1, Tags: map[string]string{"amenity": "parking", tc.key: tc.value}}
		if err := b.rememberParking(n); err != nil {
			t.Fatal(err)
		}
		if p, ok := b.parking[1]; !ok || p.Restricted != tc.restricted {
			t.Errorf("%v: %v", n.Tags, b.parking)
		}
		if err := b.rememberParking(n); err == nil {
			t.Fatal("duplicate parking ID accepted")
		}
	}
}
