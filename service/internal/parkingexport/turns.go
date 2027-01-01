package parkingexport

import (
	"cmp"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Turn links two state IDs explicitly listed by the routing engine.
type Turn struct{ From, To int }

func engineID(raw string) (int, error) {
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 || strconv.Itoa(id) != raw {
		return 0, fmt.Errorf("engine: invalid state ID %q", raw)
	}
	return id, nil
}

type directedArc struct {
	way      int64
	segment  int
	from, to int64
}

func arcOf(s State) directedArc {
	return directedArc{s.Way, s.Segment, s.From, s.To}
}

// ReadTurns checks the engine inventory independently of the candidate graph.
// Adjacency can disprove a turn but never supplies a missing one.
func ReadTurns(r io.Reader, version Version) (map[int]State, []Turn, error) {
	states := make(map[int]State)
	seen := make(map[State]bool)
	cuts := make(map[directedArc]map[int]bool)
	turns := []Turn{}
	err := scan(r, version, "engine-v1", func(fields []string) error {
		if len(fields) != 9 {
			return fmt.Errorf("engine: got %d fields, want 9", len(fields))
		}
		id, err := engineID(fields[0])
		if err != nil {
			return err
		}
		if _, ok := states[id]; ok {
			return fmt.Errorf("engine: duplicate ID %d", id)
		}
		state, err := parseState(fields[1:8])
		if err != nil {
			return fmt.Errorf("engine state %d: %w", id, err)
		}
		if seen[state] {
			return fmt.Errorf("engine: duplicate state at ID %d", id)
		}
		seen[state] = true
		states[id] = state
		arc := arcOf(state)
		if cuts[arc] == nil {
			cuts[arc] = make(map[int]bool)
		}
		cuts[arc][state.Hi] = true
		if fields[8] == "-" {
			return nil
		}
		for raw := range strings.SplitSeq(fields[8], ",") {
			to, err := engineID(raw)
			if err != nil {
				return err
			}
			turns = append(turns, Turn{id, to})
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	for id := 1; id <= len(states); id++ {
		if _, ok := states[id]; !ok {
			return nil, nil, fmt.Errorf("engine: missing state %d", id)
		}
	}
	if err := checkEngineCuts(cuts); err != nil {
		return nil, nil, err
	}
	slices.SortFunc(turns, func(a, b Turn) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
	})
	continued := make(map[int]bool)
	for i, t := range turns {
		if i > 0 && turns[i-1] == t {
			return nil, nil, fmt.Errorf("engine: duplicate turn %d -> %d", t.From, t.To)
		}
		a := states[t.From]
		b, ok := states[t.To]
		if !ok {
			return nil, nil, fmt.Errorf("engine: unknown successor %d", t.To)
		}
		if !continuousTurn(a, b, len(cuts[arcOf(a)])) {
			return nil, nil, fmt.Errorf("engine: invalid turn %d -> %d", t.From, t.To)
		}
		if b.Lo > 0 {
			continued[t.To] = true
		}
	}
	// Every interior cut is artificial. Dropping its continuation could
	// hide a legal approach, even if a different history crosses the cut.
	for id, s := range states {
		if s.Lo > 0 && !continued[id] {
			return nil, nil, fmt.Errorf("engine: missing predecessor at cut %d", id)
		}
		if s.Hi < len(cuts[arcOf(s)]) {
			next := s
			next.Lo++
			next.Hi++
			if !seen[next] {
				return nil, nil, fmt.Errorf("engine: missing history after cut %d", id)
			}
		}
	}
	return states, turns, nil
}

// Each source segment has one unordered node pair and one partition.
// Count each rank once across histories, independently in each direction.
func checkEngineCuts(cuts map[directedArc]map[int]bool) error {
	type occurrence struct {
		way     int64
		segment int
	}
	type partition struct {
		a, b int64
		last int
	}
	seen := make(map[occurrence]partition)
	for arc, ranks := range cuts {
		if arc.segment >= math.MaxInt32 {
			return fmt.Errorf("engine: invalid segment %d", arc.segment)
		}
		// Unit intervals have positive upper ranks, so n distinct ranks
		// bounded by n cover the whole arc.
		for hi := range ranks {
			if hi > len(ranks) {
				return fmt.Errorf("engine: incomplete cuts on way %d segment %d", arc.way, arc.segment)
			}
		}
		key := occurrence{arc.way, arc.segment}
		p := partition{min(arc.from, arc.to), max(arc.from, arc.to), len(ranks)}
		if prior, ok := seen[key]; ok && prior != p {
			return fmt.Errorf("engine: inconsistent partition on way %d segment %d", arc.way, arc.segment)
		}
		seen[key] = p
	}
	return nil
}

func continuousTurn(a, b State, last int) bool {
	if a.Hi < last {
		// A partition cut is not a junction or a restriction-history reset.
		return arcOf(a) == arcOf(b) && a.Hi == b.Lo && a.History == b.History
	}
	return a.To == b.From && b.Lo == 0
}
