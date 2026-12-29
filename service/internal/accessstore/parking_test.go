package accessstore

import (
	"context"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const parkingRecord = `{"id":9007199254740993,"latitude":0,"longitude":-17.2345678,"restricted":false}`

func TestParkingEvidence(t *testing.T) {
	const id int64 = 9007199254740993
	for _, tc := range []struct {
		name   string
		record string
		marked *bool
		tag    string
		want   planner.StopRestriction
	}{
		{"clear", parkingRecord, new(false), "", planner.NoRestrictionRecorded},
		{"own", strings.Replace(parkingRecord, "false", "true", 1), new(false), "", planner.RestrictionRecorded},
		{"marked road", parkingRecord, new(true), "", planner.RestrictionRecorded},
		{"unknown revision", parkingRecord, nil, "", planner.RestrictionRecorded},
		{"barrier", parkingRecord, new(false), "barrier", planner.RestrictionRecorded},
		{"qualified barrier", parkingRecord, new(false), "barrier:conditional", planner.RestrictionRecorded},
		{"plain restriction", parkingRecord, new(false), "restriction", planner.RestrictionRecorded},
		{"restriction", parkingRecord, new(false), "restriction:conditional", planner.RestrictionRecorded},
		{"conditional", parkingRecord, new(false), "access:conditional", planner.RestrictionRecorded},
		{"stopping", parkingRecord, new(false), "stopping", planner.RestrictionRecorded},
		{"parking qualifier", parkingRecord, new(false), "parking:left:conditional", planner.RestrictionRecorded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tags := map[string]string{"highway": "residential", "maxspeed": "30"}
			if tc.tag != "" {
				tags[tc.tag] = ""
			}
			nodes, err := parkingEvidence([]byte("["+tc.record+`,{"id":2,"latitude":1,"longitude":2,"restricted":false}]`), []int64{id}, tc.marked, tags)
			want := planner.ParkingNode{
				ID: id, At: planner.Point{Longitude: -17.2345678}, Restriction: tc.want,
				SiteChecked: true, NamedByMarkedSite: true,
			}
			if err != nil || len(nodes) != 2 || nodes[0] != want || !nodes[1].SiteChecked || nodes[1].NamedByMarkedSite {
				t.Fatalf("nodes = %+v, err = %v", nodes, err)
			}
		})
	}
}

func TestParkingPublication(t *testing.T) {
	for _, raw := range [][]byte{nil, []byte("[]")} {
		got, err := parkingEvidence(raw, nil, nil, nil)
		if err != nil || len(got) != 0 || (raw == nil) != (got == nil) {
			t.Fatalf("%q: %#v %v", raw, got, err)
		}
	}
	for _, raw := range []string{
		"null", "{}", "[null]", "[{}]", "[" + parkingRecord + ",{}]",
		"[" + parkingRecord + "," + parkingRecord + "]", "[" + parkingRecord + "] garbage",
	} {
		if got, err := parkingEvidence([]byte(raw), []int64{}, nil, nil); err == nil || got != nil {
			t.Errorf("accepted %s", raw)
		}
	}
	for _, change := range [][2]string{{"9007199254740993", "0"}, {"9007199254740993", "1.5"}, {"9007199254740993", "9223372036854775808"},
		{"latitude", "lat"}, {"longitude", "lng"}, {"false", "null"}, {"false", "0"},
		{"restricted", "other"}, {"-17.2345678", "181"}, {":0", ":-91"}, {":0", ":null"}} {
		raw := "[" + strings.Replace(parkingRecord, change[0], change[1], 1) + "]"
		if got, err := parkingEvidence([]byte(raw), []int64{}, nil, nil); err == nil || got != nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestParkingSiteRequiresPublicationAndTypedIdentity(t *testing.T) {
	load := planner.AccessLoad{ID: 1, SHA256: "digest"}
	for _, tc := range []struct {
		load planner.AccessLoad
		typ  string
		id   int64
	}{
		{planner.AccessLoad{}, "n", 1}, {planner.AccessLoad{ID: 1}, "n", 1}, {load, "n", 0}, {load, "", 1}, {load, "node", 1},
	} {
		if _, err := new(Store).ParkingSite(context.Background(), tc.load, tc.typ, tc.id); err == nil {
			t.Errorf("accepted %+v", tc)
		}
	}
}

func TestParkingRequiresSiteEvidence(t *testing.T) {
	raw := []byte("[" + parkingRecord + "]")
	tags := map[string]string{"highway": "residential", "maxspeed": "30"}
	if got, err := parkingEvidence(raw, nil, new(false), tags); err == nil || got != nil {
		t.Fatalf("missing membership result cleared parking: %+v, %v", got, err)
	}
}

func TestParkingWayPublication(t *testing.T) {
	const shared = "[" + parkingRecord + "]"
	for _, tc := range []struct {
		name, highway, raw string
		revision           int
		complete           bool
		service, parking   planner.StopRestriction
	}{
		{"legacy", "residential", "", 2, false, 0, 0},
		{"checked empty", "residential", "[]", 2, false, 0, 0},
		{"shared", "residential", shared, 2, true, 0, planner.NoRestrictionRecorded},
		{"incomplete", "residential", shared, 1, false, 0, planner.RestrictionRecorded},
		{"unknown", "residential", shared, 3, false, 0, planner.RestrictionRecorded},
		{"legacy service", "service", "", 2, true, planner.NoRestrictionRecorded, 0},
		{"older service", "service", shared, 1, false, planner.NoRestrictionRecorded, planner.RestrictionRecorded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var raw []byte
			if tc.raw != "" {
				raw = []byte(tc.raw)
			}
			tags := map[string]string{"highway": tc.highway, "maxspeed": "30", "bridge:conditional": ""}
			got, err := stoppingEvidence(7, tags, tc.revision, new(false), raw, []int64{})
			if err != nil || got.LevelTagsComplete != tc.complete || got.ServiceRestriction != tc.service {
				t.Fatalf("way = %+v, err = %v", got, err)
			}
			if _, ok := got.Tags["bridge:conditional"]; !ok {
				t.Fatal("lost qualified level tag")
			}
			if tc.parking != 0 && (len(got.ParkingNodes) != 1 || got.ParkingNodes[0].Restriction != tc.parking || !got.ParkingNodes[0].SiteChecked || got.ParkingNodes[0].NamedByMarkedSite) {
				t.Fatalf("parking = %+v", got.ParkingNodes)
			}
		})
	}
}
