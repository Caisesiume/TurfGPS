//go:build postgis

package accessload

import (
	"strings"
	"testing"
)

func TestParkingNoticePublication(t *testing.T) {
	ctx := t.Context()
	pool := migratedScratch(t, "turfgps_accessload_parking_notice")
	customers := "customers"
	area := Area{
		Type: 'r', ID: synthetic + 2780, Kind: "multipolygon",
		Values: Values{3: &customers},
		Lines: []Line{
			{Way: synthetic + 27801, Lons: []float64{11, 12, 12, 11, 11}, Lats: []float64{57, 57, 58, 58, 57}},
			{Way: synthetic + 27802, Lons: []float64{11.4, 11.4, 11.6, 11.6, 11.4}, Lats: []float64{57.4, 57.6, 57.6, 57.4, 57.4}},
		},
		parkingRestricted: true,
		parkingWKT:        "MULTIPOLYGON(((11 57,12 57,12 58,11 58,11 57),(11.4 57.4,11.4 57.6,11.6 57.6,11.6 57.4,11.4 57.4)))",
	}
	unsupported := area
	unsupported.ID++
	unsupported.parkingWKT = ""
	other := unsupported
	other.ID++
	other.parkingRestricted = false

	ex := &Extract{SHA256: strings.Repeat("a", 64), AreaFeatures: 3, Areas: []Area{area, unsupported, other}}
	rec, err := Load(ctx, pool, ex, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rec.AreaRows != ex.AreaFeatures {
		t.Fatalf("published %d areas, want %d", rec.AreaRows, ex.AreaFeatures)
	}

	// Access still excludes the entire square, including the parking hole.
	var unchanged, exact, unknown, nonParking bool
	err = pool.QueryRow(ctx, `
 SELECT bool_and(marked AND access = 'customers' AND
                 ST_Equals(geom::geometry, ST_MakeEnvelope(11,57,12,58,4326))),
        bool_and(parking_restricted AND ST_Covers(parking_outline, 'SRID=4326;POINT(11.2 57.2)'::geography)
                 AND NOT ST_Covers(parking_outline, 'SRID=4326;POINT(11.5 57.5)'::geography)) FILTER (WHERE osm_id=$1),
        bool_and(parking_restricted AND parking_outline IS NULL) FILTER (WHERE osm_id=$2),
        bool_and(NOT parking_restricted AND parking_outline IS NULL) FILTER (WHERE osm_id=$3)
 FROM public.access_area
 WHERE EXISTS (SELECT 1 FROM public.osm_extract_load WHERE current AND id=$4)`,
		area.ID, unsupported.ID, other.ID, rec.ID).Scan(&unchanged, &exact, &unknown, &nonParking)
	if err != nil {
		t.Fatal(err)
	}
	if !unchanged || !exact || !unknown || !nonParking {
		t.Fatalf("unchanged access=%t, exact parking=%t, unsupported=%t, other=%t", unchanged, exact, unknown, nonParking)
	}
}
