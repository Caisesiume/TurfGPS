package parkingexport

import (
	"bytes"
	"fmt"
)

// Expansion records explicit engine decisions for one source state ID.
type Expansion struct {
	From            int
	Allowed, Denied []int
	DeadEnd         bool
}

// EngineInventory encodes independent engine results. State IDs are slice
// indices plus one. Coverage checks cannot detect omitted states or false denials.
func EngineInventory(v Version, states []State, rows []Expansion) ([]byte, error) {
	if !v.valid() || len(states) == 0 || len(rows) != len(states) {
		return nil, fmt.Errorf("engine: invalid build or expansion count")
	}
	byID := make([]Expansion, len(states)+1)
	for _, r := range rows {
		if r.From < 1 || r.From > len(states) || byID[r.From].From != 0 {
			return nil, fmt.Errorf("engine: unknown or repeated source %d", r.From)
		}
		if r.DeadEnd != (len(r.Allowed) == 0) {
			return nil, fmt.Errorf("engine: inconsistent dead end at %d", r.From)
		}
		byID[r.From] = r
	}

	// Insertion order gives numeric successor order, including distinct histories.
	starts := make(map[int64][]int)
	last := make(map[directedArc]int)
	for i, s := range states {
		if s.Lo == 0 {
			starts[s.From] = append(starts[s.From], i+1)
		}
		arc := arcOf(s)
		last[arc] = max(last[arc], s.Hi)
	}

	var out bytes.Buffer
	fmt.Fprintln(&out, v.prefix("engine-v1")+fmt.Sprint(len(states)))
	for i, s := range states {
		r := byID[i+1]
		fmt.Fprintf(&out, "%d\t%s\t", r.From, s.row())
		if s.Hi < last[arcOf(s)] {
			// ReadTurns verifies the sole continuation's arc, cut and history.
			if len(r.Allowed) != 1 || len(r.Denied) != 0 {
				return nil, fmt.Errorf("engine: expected continuation at %d", r.From)
			}
			fmt.Fprintln(&out, r.Allowed[0])
		} else if err := r.writeSuccessors(&out, starts[s.To]); err != nil {
			return nil, err
		}
	}
	if _, _, err := ReadTurns(bytes.NewReader(out.Bytes()), v); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Candidates constrain coverage only. Every outcome must come from the engine.
func (r Expansion) writeSuccessors(out *bytes.Buffer, candidates []int) error {
	decisions := make(map[int]bool)
	for _, id := range r.Allowed {
		decisions[id] = true
	}
	for _, id := range r.Denied {
		decisions[id] = false
	}
	if len(decisions) != len(r.Allowed)+len(r.Denied) || len(decisions) != len(candidates) {
		return fmt.Errorf("engine: repeated or wrong number of outcomes at %d", r.From)
	}
	sep := ""
	for _, id := range candidates {
		allowed, ok := decisions[id]
		if !ok {
			return fmt.Errorf("engine: missing decision %d -> %d", r.From, id)
		}
		if allowed {
			fmt.Fprintf(out, "%s%d", sep, id)
			sep = ","
		}
	}
	if r.DeadEnd {
		out.WriteByte('-')
	}
	out.WriteByte('\n')
	return nil
}
