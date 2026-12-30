package obstacleinventory

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

type bridgeWalk struct {
	load   planner.AccessLoad
	digest string
	spans  []planner.WalkSpan
	tags   map[int64]map[string]string
}

func readBridgePlan(path string, load int64, expected string, a *audit) (*bridgeWalk, error) {
	if expected == "" {
		return nil, fmt.Errorf("-bridge-plan requires -expected-sha256")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if err != nil {
		return nil, err
	}
	// Reuse publication, site, continuity and exact target validation. Review
	// findings are independent of this source-only comparison.
	publication := planner.AccessLoad{ID: load, SHA256: expected}
	p, err := elevation.Preflight(context.Background(), publication, string(data), elevation.ReviewFiles{})
	if err != nil {
		return nil, err
	}
	if p.Mode != "walk" {
		return nil, fmt.Errorf("expected a walk plan")
	}
	for _, span := range p.Spans {
		a.ways[span.WayID] = nil
	}
	return &bridgeWalk{load: publication, digest: fmt.Sprintf("%x", sha256.Sum256(data)), spans: p.Spans, tags: make(map[int64]map[string]string)}, nil
}

type sourceEdge struct {
	Way    string `json:"way"`
	From   string `json:"from_node"`
	To     string `json:"to_node"`
	Bridge string `json:"bridge,omitempty"`
}

// Bind coordinates within each named way, then join across ways by ID.
// Repeated coordinates would make the source position ambiguous.
func positions(a *audit, way int64) (map[planner.Point]int, error) {
	refs := a.ways[way]
	if len(refs) < 2 {
		return nil, fmt.Errorf("missing or incomplete way %d", way)
	}
	index := make(map[planner.Point]int, len(refs))
	for i, id := range refs {
		xy := a.nodes[id]
		if id <= 0 || xy == nil {
			return nil, fmt.Errorf("missing node %d on way %d", id, way)
		}
		point := planner.Point{Latitude: xy.Y, Longitude: xy.X}
		if _, ok := index[point]; ok {
			return nil, fmt.Errorf("ambiguous position on way %d", way)
		}
		index[point] = i
	}
	return index, nil
}

func (b *bridgeWalk) report(a *audit, out *json.Encoder) error {
	indices := make(map[int64]map[planner.Point]int)
	edges := make([]sourceEdge, 0, len(b.spans))
	var previous, deck int64
	var entry, exit, count int
	for i, s := range b.spans {
		way := s.WayID
		index := indices[way]
		if index == nil {
			var err error
			index, err = positions(a, way)
			if err != nil {
				return err
			}
			indices[way] = index
		}
		from, okFrom := index[s.From]
		to, okTo := index[s.To]
		if !okFrom || !okTo || (from+1 != to && to+1 != from) {
			return fmt.Errorf("span %d: no adjacent pair on way %d", i+1, way)
		}
		refs := a.ways[way]
		if i > 0 && previous != refs[from] {
			return fmt.Errorf("span %d: disconnected nodes %d and %d", i+1, previous, refs[from])
		}
		previous = refs[to]
		tag, tagged := b.tags[way]["bridge"]
		switch {
		case tag == "yes":
			if i == 0 || i == len(b.spans)-1 {
				return fmt.Errorf("missing bridge approach")
			}
			if deck == 0 {
				deck, entry = way, from
			} else if deck != way || b.spans[i-1].WayID != deck {
				return fmt.Errorf("expected one continuous deck traversal")
			}
			count++
			exit = to
		case !tagged || tag == "no":
		default:
			return fmt.Errorf("unsupported bridge tag on way %d", way)
		}
		edges = append(edges, sourceEdge{decimal(way), decimal(refs[from]), decimal(refs[to]), tag})
	}
	last := len(a.ways[deck]) - 1
	endToEnd := entry == 0 && exit == last || entry == last && exit == 0
	if deck == 0 || count != last || !endToEnd {
		return fmt.Errorf("missing complete bridge=yes deck")
	}
	return out.Encode(map[string]any{"status": "topology_match", "load_id": decimal(b.load.ID), "pbf_sha256": b.load.SHA256, "plan_sha256": b.digest, "deck_way": decimal(deck), "spans": edges})
}
