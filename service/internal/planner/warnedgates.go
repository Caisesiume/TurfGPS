package planner

import "maps"

// matchesWarnedGates only vetoes disagreement with the ordinary check.
// stretches merges adjacent hits, so sameWarnedDrive must still prove
// the traversal and count gate passages across stop seams.
func matchesWarnedGates(original Leg, trace []SourceSpan) bool {
	checked := make(map[int64]bool)
	for _, mark := range original.Marked {
		if mark.Kind == "barrier" {
			checked[mark.OSMID] = true
		}
	}
	reached := make(map[int64]bool)
	for _, s := range trace {
		if s.GateA && (s.From == 0 || s.To == 0) {
			reached[s.A] = true
		}
		if s.GateB && (s.From == 1 || s.To == 1) {
			reached[s.B] = true
		}
	}
	return maps.Equal(checked, reached)
}
