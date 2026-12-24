package planner

import (
	"context"
	"reflect"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestClassifyAccessOnlyPromotedZones(t *testing.T) {
	t.Parallel()
	kind := int16(9)
	zones := []corridor.Zone{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}, {ID: 5, Name: "Fifth", TypeID: &kind}}
	p, req := promotionFixture(t, zones, zones[:1], nil)
	setTestCap(t, p, 4)
	roads, err := p.Promote(t.Context(), req, func(context.Context, Journey, []corridor.Zone, int) ([]int32, error) {
		return []int32{5, 1, 4, 2}, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	got := roads[0].ClassifyAccess(map[int32]AccessClass{
		1: AccessParkAndWalk,
		2: AccessExcluded,
		3: AccessDirectRoad, // outside the promotion
		4: AccessUncertain,
		5: AccessDirectRoad,
	})
	want := []AccessClass{AccessDirectRoad, AccessParkAndWalk, AccessUncertain, AccessExcluded}
	if len(got) != len(want) {
		t.Fatalf("got %d candidates, want %d", len(got), len(want))
	}
	for i, candidate := range got {
		if !reflect.DeepEqual(candidate.Zone(), roads[0].Zones[i]) || candidate.Class() != want[i] {
			t.Fatalf("candidate %d: got %+v, want zone %+v with class %v", i, candidate, roads[0].Zones[i], want[i])
		}
	}

	*got[0].Zone().TypeID = 0
	if *roads[0].Zones[0].TypeID != 9 {
		t.Error("classified zone changed the promotion's type metadata")
	}

	// The same zone on another road has no result for that road.
	other := roads[1].ClassifyAccess(nil)
	if len(other) != 1 || other[0].Zone() != zones[0] || other[0].Class() != AccessUncertain {
		t.Errorf("missing result on second road: %+v", other)
	}
	if empty := roads[2].ClassifyAccess(nil); len(empty) != 0 {
		t.Errorf("empty promotion produced %+v", empty)
	}
}

func TestClassifyAccessMissingOrInvalid(t *testing.T) {
	t.Parallel()
	p := Promotion{Zones: []corridor.Zone{{ID: 1}, {ID: 2}}}
	// Exercise the entire uint8 range, including the zero value.
	for raw := range 256 {
		class := AccessClass(raw)
		got := p.ClassifyAccess(map[int32]AccessClass{2: class})
		if len(got) != 2 || got[0].Zone() != p.Zones[0] || got[0].Class() != AccessUncertain {
			t.Fatalf("input %d: missing outcome must stay uncertain, got %+v", raw, got)
		}
		want := AccessUncertain
		switch class {
		case AccessDirectRoad, AccessParkAndWalk, AccessExcluded:
			want = class
		}
		if got[1].Zone() != p.Zones[1] || got[1].Class() != want {
			t.Errorf("input %d: got %+v, want zone 2 with class %v", raw, got[1], want)
		}
	}
}
