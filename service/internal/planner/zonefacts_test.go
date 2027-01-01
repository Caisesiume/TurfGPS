package planner

import (
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestZoneFactsCheckedEdits(t *testing.T) {
	b, checks := threeMemberPrefix(t)
	kind := int16(42)
	b.road.Zones[1].TypeID = &kind
	b.road.Zones[1].TakeoverPoints = 32767
	b.road.Zones[1].PointsPerHour = 12
	shown := prefixReviewOffer(t, b, checks)
	review := startZoneReview(t, shown)
	verify := func(r *ZoneReview, a PresentedAlternative) {
		t.Helper()
		zones, err := a.MapZones()
		if err != nil {
			t.Fatal(err)
		}
		for _, z := range zones {
			f, ok := z.ReviewFacts()
			if !ok || f.AdditionalTime == nil {
				t.Fatal(z.ID, f)
			}
			if z.ID == 2 {
				if f.TakeoverPoints != 32767 || f.PointsPerHour != 12 || f.TypeID == nil || *f.TypeID != 42 {
					t.Fatal(f)
				}
				*f.TypeID = 5
			} else if f.TakeoverPoints != 0 || f.PointsPerHour != 0 || f.TypeID != nil {
				t.Fatal(f)
			}
			_, without, err := r.Reject(t.Context(), z.ID)
			if err != nil || *f.AdditionalTime != a.Stops[0].Time-without.JourneyTotal {
				t.Fatal(z.ID, *f.AdditionalTime, a.Stops[0].Time, without.JourneyTotal, err)
			}
			*f.AdditionalTime = -time.Second
			again, _ := z.ReviewFacts()
			if *again.AdditionalTime < 0 || (z.ID == 2 && *again.TypeID != 42) {
				t.Fatal("mutable facts")
			}
		}
	}
	verify(review, shown)
	next, pair, err := review.Reject(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	verify(next, pair)
	last, single, err := next.Reject(t.Context(), 3)
	if err != nil {
		t.Fatal(err)
	}
	verify(last, single)
	restored, a, err := last.Undo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	verify(restored, a)
}

func TestZoneFactsReserve(t *testing.T) {
	t.Run("single", func(t *testing.T) {
		a, _ := reserveCheckOffer(t)
		checkZoneFactsReserve(t, a)
	})
	t.Run("two", func(t *testing.T) {
		a, _ := twoReserveOffer(t)
		checkZoneFactsReserve(t, a)
	})
}

func checkZoneFactsReserve(t *testing.T, a PresentedAlternative) {
	t.Helper()
	r, id := exhaustPriced(t, NewZoneReviewWithBound(a, reserveCheckBound(t, 36*time.Second)))
	pending, _ := rejectZone(t, r, id)
	p, err := pending.ReserveProposal(t.Context())
	if err != nil || p == nil {
		t.Fatal(err)
	}
	if _, ok := p.Zone.ReviewFacts(); ok {
		t.Fatal("proposal exposed facts")
	}
	_, report, err := pending.AcceptReserve(t.Context(), p.Zone.ID)
	if err != nil {
		t.Fatal(err)
	}
	zones, err := report.MapZones()
	if err != nil || len(zones) != 3 {
		t.Fatal(zones, err)
	}
	for _, z := range zones {
		f, ok := z.ReviewFacts()
		if z.ID == p.Zone.ID {
			if ok {
				t.Fatal("accepted reserve exposed facts")
			}
		} else if !ok || f.AdditionalTime == nil {
			t.Fatal("lost selected facts", z.ID)
		}
	}
	for i := range report.Stops {
		if report.Stops[i].Zone == p.Zone.ID {
			report.Stops[i].ReserveUpperBound = 0
		}
	}
	changed, err := report.MapZones()
	if err != nil {
		t.Fatal(err)
	}
	for _, z := range changed {
		if _, ok := z.ReviewFacts(); z.ID == p.Zone.ID && ok {
			t.Fatal("cleared bound exposed reserve facts")
		}
	}
}

func TestZoneFactsFrozenByID(t *testing.T) {
	kind := int16(9)
	road := Promotion{Zones: []corridor.Zone{
		{ID: 1, Name: "One", TypeID: &kind, TakeoverPoints: 5},
		{ID: 2, Name: "Two", PointsPerHour: -1},
		{ID: 3, Name: "Three", TypeID: new(int16)},
		{ID: 4, Name: "Four", TakeoverPoints: -1},
	}}
	promoted := promotedMapZones(road.Route, []Promotion{road})
	kind = 10
	road.Zones[0].TakeoverPoints = 0
	price := time.Second + time.Nanosecond
	a, err := (RecommendationView{}).present(Alternative{JourneyTotal: time.Minute, Stops: []Stop{
		{Zone: 2, At: home, Time: price},
		{Zone: 1, At: shops, Time: price},
		{Zone: 3, At: shops, Time: price},
		{Zone: 4, At: shops, Time: price},
	}}, promoted)
	if err != nil {
		t.Fatal(err)
	}
	zones, err := a.MapZones()
	if err != nil || len(zones) != 4 {
		t.Fatal(zones, err)
	}
	for _, z := range zones {
		f, ok := z.ReviewFacts()
		if z.ID != 1 {
			if ok {
				t.Fatal("invalid facts", z.ID, f)
			}
			continue
		}
		if !ok || f.TakeoverPoints != 5 || f.TypeID == nil || *f.TypeID != 9 || f.AdditionalTime == nil || *f.AdditionalTime != price || z.Point == z.Stop {
			t.Fatal(z, f)
		}
		for field, change := range map[string]func(*MapZone){
			"id":    func(m *MapZone) { m.ID++ },
			"name":  func(m *MapZone) { m.Name += "!" },
			"point": func(m *MapZone) { m.Point = m.Stop },
			"stop":  func(m *MapZone) { m.Stop = m.Point },
		} {
			changed := z
			change(&changed)
			if _, ok := changed.ReviewFacts(); ok {
				t.Errorf("facts survived changed %s", field)
			}
		}
	}
	a.Stops[1].Time++
	changed, err := a.MapZones()
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := changed[1].ReviewFacts(); ok {
		t.Errorf("changed stop exposed facts %v", f)
	}
}
