package planner

import "testing"

func fullTerrain() TerrainEvidence {
	return TerrainEvidence{
		MappedTerrain:   true,
		KnownSurface:    true,
		KnownBarriers:   true,
		ClearStructures: true,
		KnownLevels:     true,
		ConnectedPath:   true,
		CompleteProfile: true,
		RoutedDistance:  true,
	}
}

func TestTerrainMissingBarriersAlone(t *testing.T) {
	t.Parallel()
	e := fullTerrain()
	e.KnownBarriers = false
	for _, walking := range []bool{false, true} {
		if !e.weak(walking) {
			t.Errorf("walking=%t: missing barrier information alone must lower confidence", walking)
		}
	}
}

func TestTerrainEvidenceOrdering(t *testing.T) {
	t.Parallel()
	// The deployment's lower label sorts after its supported label.
	labels := ConfidenceLabels{Supported: " A ", Uncertain: " Z "}
	const (
		terrain = 1 << iota
		surface
		barriers
		structures
		levels
		path
		profile
		routed
		combinations
	)
	const direct = terrain | surface | barriers | structures | levels
	for _, walking := range []bool{false, true} {
		required := direct
		if walking {
			required |= path | profile | routed
		}
		var recorded [combinations]string
		for mask := range combinations {
			e := TerrainEvidence{
				MappedTerrain:   mask&terrain != 0,
				KnownSurface:    mask&surface != 0,
				KnownBarriers:   mask&barriers != 0,
				ClearStructures: mask&structures != 0,
				KnownLevels:     mask&levels != 0,
				ConnectedPath:   mask&path != 0,
				CompleteProfile: mask&profile != 0,
				RoutedDistance:  mask&routed != 0,
			}
			want := labels.Supported
			if mask&required != required {
				want = labels.Uncertain
			}
			if e.weak(walking) != (want == labels.Uncertain) {
				t.Fatalf("walking=%t evidence=%+v: wrong weakness for %q", walking, e, want)
			}
			got, err := labels.level(e, walking)
			if err != nil || got != want {
				t.Fatalf("walking=%t evidence=%+v: level = %q, %v, want %q", walking, e, got, err, want)
			}
			recorded[mask] = got
		}
		for superset, level := range recorded {
			for subset, other := range recorded {
				if subset&superset == subset && level == labels.Uncertain && other == labels.Supported {
					t.Fatalf("walking=%t: removing evidence %08b -> %08b raised confidence", walking, superset, subset)
				}
			}
		}
	}
}

func TestTerrainRejectsInvalidLabels(t *testing.T) {
	t.Parallel()
	for _, labels := range []ConfidenceLabels{
		{},
		{Supported: " \t", Uncertain: "B"},
		{Supported: "A", Uncertain: "\n\u00a0"},
		{Supported: "same", Uncertain: "same"},
		{Supported: "same", Uncertain: " same "},
	} {
		for _, e := range []TerrainEvidence{{}, fullTerrain()} {
			if got, err := labels.level(e, true); err == nil || got != "" {
				t.Errorf("labels=%+q evidence=%+v: got %q, %v, want empty label and error", labels, e, got, err)
			}
		}
	}
}
