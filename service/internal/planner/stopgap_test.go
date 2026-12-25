package planner

import (
	"context"
	"errors"
	"testing"
)

type gapTable struct {
	clearAccess
	blocked Point
	err     error
	gaps    [][2]Point
}

func (m *gapTable) StopGapBlocked(_ context.Context, stop, end Point) (bool, error) {
	m.gaps = append(m.gaps, [2]Point{stop, end})
	return stop == m.blocked, m.err
}

func TestStopGapBothEnds(t *testing.T) {
	t.Parallel()
	for _, stop := range []Point{home, shops} {
		table := &gapTable{blocked: stop}
		p, err := New(placed{start: northBy(2), end: northBy(3)}, copyHeld, table, clearAccess{}, EndsWithin(5))
		if err != nil {
			t.Fatal(err)
		}
		leg, err := p.PlanLeg(t.Context(), LegEnd{At: home}, LegEnd{At: shops})
		if !errors.Is(err, ErrCrossesMarking) || leg.Shape != nil {
			t.Fatalf("served across a marking at %v, checked %v", stop, table.gaps)
		}
		want := [2]Point{home, northBy(2)(home)}
		if stop == shops {
			want = [2]Point{shops, northBy(3)(shops)}
		}
		if len(table.gaps) == 0 || table.gaps[len(table.gaps)-1] != want {
			t.Fatalf("checked %v, want %v", table.gaps, want)
		}
		if _, err = p.Plan(t.Context(), Request{Origin: home, Destination: shops}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStopGapRequiresEvidence(t *testing.T) {
	t.Parallel()
	for _, table := range []AccessMarkings{clearAccess{}, &gapTable{err: ErrNoRoute}} {
		p, err := New(placed{start: at, end: northBy(1)}, copyHeld, table, clearAccess{}, EndsWithin(5))
		if err != nil {
			t.Fatal(err)
		}
		from := LegEnd{At: home, EnteredByUser: true}
		to := LegEnd{At: shops, EnteredByUser: true, UserStop: true}
		leg, err := p.PlanLeg(t.Context(), from, to)
		if !errors.Is(err, ErrAccessUnchecked) || leg.Shape != nil || leg.Warned {
			t.Fatalf("unchecked gap gave leg %v, err %v", leg, err)
		}
	}
}

func TestDrivingResolutionDoesNotHideGap(t *testing.T) {
	t.Parallel()
	car := northBy(2)(home)
	table := &gapTable{blocked: home}
	engine := splitEngine{resolve: func(StoppingPosition) *DrivingStop { return &DrivingStop{At: car, WayID: 42} }}
	p, err := New(engine, copyHeld, table, clearAccess{}, EndsWithin(5))
	if err != nil {
		t.Fatal(err)
	}
	pos := StoppingPosition{At: home}
	if got, err := p.resolveDrivingStop(t.Context(), pos); err != nil || got != nil {
		t.Fatalf("resolved across gate: %v, %v", got, err)
	}
	table.err = errors.New("query failed")
	if got, err := p.resolveDrivingStop(t.Context(), pos); !errors.Is(err, ErrAccessUnchecked) || got != nil {
		t.Fatalf("unchecked gap: %v, %v", got, err)
	}
}
