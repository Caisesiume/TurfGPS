package valhalla

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestDrivingStopCorrelation(t *testing.T) {
	t.Parallel()
	const way = 9000000000000001302
	const edge = `{"way_id":9000000000000001302,"correlated_lat":0,"correlated_lon":-60.01}`
	pos := planner.StoppingPosition{At: planner.Point{Latitude: 0.0000011, Longitude: -60.01}, Feature: planner.StopFeature{OSMType: "w", OSMID: way, Kind: planner.MappedPermission, Restriction: planner.NoRestrictionRecorded}}
	for _, tc := range []struct {
		name, edges         string
		resolved, malformed bool
	}{
		{"one", edge, true, false},
		{"both directions", edge + "," + edge, true, false},
		{"empty", "", false, false},
		{"adjacent way", `{"way_id":9000000000000001303,"correlated_lat":0,"correlated_lon":-60.01}`, false, false},
		{"junction", edge + `,{"way_id":7,"correlated_lat":0,"correlated_lon":-60.01}`, false, false},
		{"different points", edge + `,{"way_id":9000000000000001302,"correlated_lat":0,"correlated_lon":-60.02}`, false, false},
		{"missing latitude", `{"way_id":9000000000000001302,"correlated_lon":-60.01}`, false, true},
		{"missing longitude", `{"way_id":9000000000000001302,"correlated_lat":0}`, false, true},
		{"out of range", `{"way_id":9000000000000001302,"correlated_lat":-91,"correlated_lon":-60.01}`, false, true},
		{"missing way", edge + `,{"correlated_lat":0,"correlated_lon":-60.01}`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req locateRequest
				if r.Method != "POST" || r.URL.Path != "/locate" || json.NewDecoder(r.Body).Decode(&req) != nil || req.Costing != "auto" || len(req.Locations) != 1 || req.Locations[0] != (location{Lat: pos.At.Latitude, Lon: pos.At.Longitude}) {
					t.Errorf("wrong car correlation request: %+v", req)
				}
				_, _ = w.Write([]byte(`[{"input_lat":0.000001,"input_lon":-60.01,"edges":[` + tc.edges + `]}]`))
			}))
			defer srv.Close()
			client, err := New(srv.URL, 5*time.Second)
			if err != nil {
				t.Fatal(err)
			}

			got, err := client.ResolveDrivingStop(t.Context(), pos)
			if (err != nil) != tc.malformed || (got != nil) != tc.resolved {
				t.Fatalf("resolution %+v, error %v", got, err)
			}
			if got != nil && (got.At != (planner.Point{Longitude: -60.01}) || got.WayID != way || got.NodeID != 0 || len(got.JoinedWays) != 0) {
				t.Fatalf("wrong network stop %+v", got)
			}
		})
	}
}

func TestDrivingStopSharedParking(t *testing.T) {
	t.Parallel()
	const way = 9000000000000001302
	const edge = `{"way_id":9000000000000001302,"correlated_lat":57.1,"correlated_lon":11.2}`
	const other = `{"way_id":9000000000000001303,"correlated_lat":57.1,"correlated_lon":11.2}`
	pos := planner.StoppingPosition{
		At: planner.Point{Latitude: 57.1, Longitude: 11.2}, DrivingWayID: way,
		Feature: planner.StopFeature{Kind: planner.MappedParking, OSMType: "n", OSMID: way + 1,
			Restriction: planner.NoRestrictionRecorded, SiteChecked: true},
	}
	for _, tc := range []struct {
		name, edges string
		resolved    bool
	}{
		{"shared", edge, true},
		{"both directions", edge + "," + edge, true},
		{"way matches node ID only", other, false},
		{"junction", edge + "," + other, false},
		{"drift", `{"way_id":9000000000000001302,"correlated_lat":57.1,"correlated_lon":11.200001}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`[{"input_lat":57.1,"input_lon":11.2,"edges":[` + tc.edges + `]}]`))
			}))
			defer srv.Close()
			client, err := New(srv.URL, 5*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			got, err := client.ResolveDrivingStop(t.Context(), pos)
			if err != nil || (got != nil) != tc.resolved {
				t.Fatalf("resolution %+v, error %v", got, err)
			}
			if got != nil && (got.At != pos.At || got.WayID != way || got.NodeID != 0 || len(got.JoinedWays) != 0) {
				t.Fatalf("wrong network stop %+v", got)
			}
		})
	}
	pos.At.Latitude = 57.1000001
	if got, err := drivingStop([]byte(`[{"input_lat":57.1,"input_lon":11.2,"edges":[`+edge+`]}]`), pos); got != nil || err != nil {
		t.Fatalf("truncated echo cannot establish exact parking: %+v %v", got, err)
	}
}

func TestDrivingStopNeedsWayEvidence(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	client, err := New(srv.URL, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	pos := planner.StoppingPosition{Feature: planner.StopFeature{OSMType: "n", OSMID: 7, Kind: planner.MappedParking, Restriction: planner.NoRestrictionRecorded}}
	for _, typ := range []string{"n", "r"} {
		pos.Feature.OSMType = typ
		if got, err := client.ResolveDrivingStop(t.Context(), pos); got != nil || err != nil {
			t.Fatal("unproven feature reached engine")
		}
	}
	for name, modify := range map[string]func(*planner.StoppingPosition){
		"missing way":  func(p *planner.StoppingPosition) { p.DrivingWayID = 0 },
		"missing node": func(p *planner.StoppingPosition) { p.Feature.OSMID = 0 },
		"service node": func(p *planner.StoppingPosition) { p.Feature.Kind = planner.MappedServiceRoad },
		"relation":     func(p *planner.StoppingPosition) { p.Feature.OSMType = "r" },
		"unchecked":    func(p *planner.StoppingPosition) { p.Feature.SiteChecked = false },
		"marked":       func(p *planner.StoppingPosition) { p.Feature.NamedByMarkedSite = true },
		"unknown":      func(p *planner.StoppingPosition) { p.Feature.Restriction = 0 },
		"restricted":   func(p *planner.StoppingPosition) { p.Feature.Restriction = planner.RestrictionRecorded },
	} {
		p := pos
		p.Feature.OSMType, p.Feature.SiteChecked, p.DrivingWayID = "n", true, 42
		modify(&p)
		if got, err := client.ResolveDrivingStop(t.Context(), p); got != nil || err != nil {
			t.Errorf("%s reached engine: %+v %v", name, got, err)
		}
	}
	pos.Feature.OSMType = "w"
	if got, err := client.ResolveDrivingStop(t.Context(), pos); err == nil || got != nil {
		t.Fatal("lost service error")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := client.ResolveDrivingStop(ctx, pos); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %+v %v", got, err)
	}
}

func TestDrivingStopRequiresMatchingResponse(t *testing.T) {
	t.Parallel()
	pos := planner.StoppingPosition{Feature: planner.StopFeature{OSMType: "w", OSMID: 7}}
	for _, raw := range []string{`[]`, `[{},{}]`, `[{"input_lon":0,"edges":null}]`, `[{"input_lat":1,"input_lon":0,"edges":null}]`, `[{"input_lat":0,"input_lon":0}]`} {
		if got, err := drivingStop([]byte(raw), pos); got != nil || err == nil {
			t.Errorf("accepted malformed result %s", raw)
		}
	}
	if got, err := drivingStop([]byte(`[{"input_lat":0,"input_lon":0,"edges":null}]`), pos); got != nil || err != nil {
		t.Errorf("no road: %+v %v", got, err)
	}
}

func TestDrivingStopRejectsDuplicateEvidence(t *testing.T) {
	t.Parallel()
	pos := planner.StoppingPosition{Feature: planner.StopFeature{OSMType: "w", OSMID: 7}}
	const prefix = `[{"input_lat":0,"input_lon":0,"edges":[{`
	const point = `"correlated_lat":0,"correlated_lon":0`
	const end = `}]}]`
	for _, raw := range []string{
		prefix + `"way_id":8,"way_id":7,` + point + end,
		prefix + `"way_id":7,"way_id":8,` + point + end,
		prefix + `"way_id":null,"WAY_ID":7,` + point + end,
		prefix + `"way_id":8,"way_\u0069d":7,` + point + end,
		prefix + `"way_id":7,"correlated_lon":181,` + point + end,
		prefix + `"way_id":7,"correlated_lat":1,` + point + end,
		`[{"input_lat":5,"input_lat":0,"input_lon":0,"edges":null}]`,
		`[{"input_lat":0,"input_lon":0,"edges":null,"edges":[{"way_id":7,` + point + end,
	} {
		if got, err := drivingStop([]byte(raw), pos); got != nil || err == nil {
			t.Errorf("duplicate fields gave %+v, %v: %s", got, err, raw)
		}
	}
}

func TestStopEchoUsesSerializedCoordinate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		point       planner.Point
		echo, wrong string
	}{
		{planner.Point{Latitude: 57.1400109, Longitude: -11.7045009}, `"input_lat":57.140010,"input_lon":-11.704500`, `"input_lat":57.140011,"input_lon":-11.704501`},
		{planner.Point{Latitude: -57.1400109, Longitude: 11.7045009}, `"input_lat":-57.140010,"input_lon":11.704500`, `"input_lat":-57.140010,"input_lon":11.704501`},
		{planner.Point{Latitude: 1.000001, Longitude: -1.000001}, `"input_lat":1.000001,"input_lon":-1.000001`, `"input_lat":1,"input_lon":-1`},
	} {
		pos := planner.StoppingPosition{At: tc.point, Feature: planner.StopFeature{OSMType: "w", OSMID: 7}}
		decode := func(fields string) (*planner.DrivingStop, error) {
			return drivingStop([]byte(`[{`+fields+`,"edges":[{"way_id":7,"correlated_lat":0,"correlated_lon":0}]}]`), pos)
		}
		if got, err := decode(tc.echo); err != nil || got == nil {
			t.Errorf("valid echo %s: %v", tc.echo, err)
		}
		if got, err := decode(tc.wrong); err == nil || got != nil {
			t.Errorf("accepted wrong echo %s", tc.wrong)
		}
	}
}
