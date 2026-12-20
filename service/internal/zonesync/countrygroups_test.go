package zonesync

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestZoneIDsByCountry(t *testing.T) {
	t.Parallel()

	const record = `{"id":%d,"name":"Zone","latitude":1,"longitude":2,` +
		`"dateCreated":"2024-01-01","totalTakeovers":0,"takeoverPoints":1,` +
		`"pointsPerHour":0,"region":%s}`

	records := []string{
		fmt.Sprintf(record, 1, `{"id":7,"name":"Westland"}`),
		fmt.Sprintf(record, 2, `{"id":8,"name":"North","country":"xy"}`),
		fmt.Sprintf(record, 3, `{"id":7,"name":"Westland"}`),
		fmt.Sprintf(record, 4, `{"id":9,"name":"South","country":"xy"}`),
		fmt.Sprintf(record, 5, `{"id":10,"name":"Eastland"}`),
	}
	fetch := &fakeFetch{body: []byte("[" + strings.Join(records, ",") + "]"), status: 200}
	r := testRunner(t, okStore(), fetch.fetch)
	zones, ok := r.receive(t.Context(), r.log, &Result{})
	if !ok || len(zones) != len(records) {
		t.Fatalf("received %d zones, want %d", len(zones), len(records))
	}

	// Decode separately so the comparison also catches writes through pointers.
	before, err := ParseAllZones(fetch.body)
	if err != nil {
		t.Fatal(err)
	}
	groups := zoneIDsByCountry(zones)

	t.Run("AC1", func(t *testing.T) {
		if got := groups["Westland"]; !slices.Equal(got, []int32{1, 3}) {
			t.Errorf("region.name group Westland = %v, want [1 3]", got)
		}
	})

	t.Run("AC2", func(t *testing.T) {
		want := map[string][]int32{"Westland": {1, 3}, "xy": {2, 4}, "Eastland": {5}}
		if !reflect.DeepEqual(groups, want) {
			t.Errorf("country groups = %v, want %v", groups, want)
		}
	})

	if !reflect.DeepEqual(zones, before) {
		t.Error("grouping changed the fetched records")
	}
}
