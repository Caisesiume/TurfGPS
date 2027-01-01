//go:build valhalla

package planner

import (
	"encoding/json"
	"os"
	"testing"
)

// TestViaWayEngineWitnesses writes the checked walks before this package runs.
func TestRoutedParkingViaWayHistory(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("TURFGPS_TEST_PARKING_WALKS"))
	if err != nil {
		t.Fatal(err)
	}
	var routed viaWayWalks
	if err := json.Unmarshal(raw, &routed); err != nil {
		t.Fatal(err)
	}
	checkParkingViaWayHistory(t, &routed)
}
