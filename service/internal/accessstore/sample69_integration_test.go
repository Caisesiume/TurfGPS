//go:build valhalla

package accessstore_test

import (
	"encoding/json"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// One-off evidence for #69. Preserve every answer, including refusals.
// The first two pairs are from TestGeneralRoutesOnTheExtract. The remaining
// endpoints are street nodes in the same central Göteborg OSM extract.
func TestCaptureGeneralRoutes69(t *testing.T) {
	fx := setUp(t)
	p, err := planner.New(fx.routing, heldCopy{}, fx.store, fx.routing.TileIdentity(input(t, "TURFGPS_TEST_TILE_RECORD")),
		planner.AvoidUpTo(testAvoidance), planner.EndsWithin(100)) // same metres as the Valhalla integration test
	if err != nil {
		t.Fatal(err)
	}
	node := func(id int64) planner.Point {
		n, ok := fx.opl.nodes[id]
		if !ok {
			t.Fatalf("missing node %d", id)
		}
		return planner.Point{Latitude: n.lat, Longitude: n.lon}
	}
	west := planner.Point{Latitude: 57.7036, Longitude: 11.9611}
	for i, req := range []planner.Request{
		{Origin: west, Destination: planner.Point{Latitude: 57.708586, Longitude: 11.974352}},
		{Origin: west, Destination: planner.Point{Latitude: 57.7052, Longitude: 11.9714}},
		{Origin: node(3499249066), Destination: node(318138383)},   // Rosenlundsgatan to Barnhusgatan
		{Origin: node(8713061024), Destination: node(25706069)},    // Sten Sturegatan to Packhusplatsen
		{Origin: node(5627309976), Destination: node(30479501)},    // Operagatan to Storgatan
		{Origin: node(1707823486), Destination: node(10741757101)}, // Sahlgrensgatan to Bohusgatan
		{Origin: node(8858106359), Destination: node(124097723)},   // Stora Badhusgatan to Basargatan
		{Origin: node(1913168772), Destination: node(175671779)},   // Engelbrektsgatan to Kvarnbergsgatan
		{Origin: node(25733648), Destination: node(8713061024)},    // Otterhällegatan to Sten Sturegatan
		{Origin: node(318138383), Destination: node(1707823486)},   // Barnhusgatan to Sahlgrensgatan
		{Origin: node(30479501), Destination: node(1277523489)},    // Storgatan to Nils Ericsonsgatan
		{Origin: node(124097723), Destination: node(12285278356)},  // Basargatan to Norra Liden
	} {
		routes, err := p.GeneralRoutes(t.Context(), req)
		if err != nil {
			t.Logf("REFUSAL69 %d %v", i, err)
		}
		data, err := json.Marshal(struct {
			Request planner.Request
			Routes  []planner.Journey
		}{req, routes})
		if err != nil {
			t.Fatal(err)
		}
		// Keep each log line short and make missing fragments detectable.
		for off := 0; off < len(data); off += 3000 {
			t.Logf("SAMPLE69 %d %d %d %s", i, off, len(data), data[off:min(off+3000, len(data))])
		}
	}
}
