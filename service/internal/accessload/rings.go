package accessload

// retainedArea runs only after a marked relation's FR-144 skip. Never
// splice across a missing node. Preserve member order and node direction
// for the same role-independent polygonization as a complete relation.
func (p *nodesPass) retainedArea(r areaRelation, members map[int64][]int64) Area {
	area := Area{Type: 'r', ID: r.id, Kind: r.kind, Values: r.values, partial: true}
	graph := map[int64]*ringVertex{}
	for _, id := range r.ways {
		nodes := members[id]
		if len(nodes) < 2 {
			continue
		}

		// line fails only for a missing node.
		lons, lats, err := p.line(nodes)
		if err != nil {
			continue
		}

		i := len(area.Lines)
		area.Lines = append(area.Lines, Line{Way: id, Lons: lons, Lats: lats})

		a, b := nodes[0], nodes[len(nodes)-1]
		if a == b {
			continue
		}
		if graph[a] == nil {
			graph[a] = &ringVertex{}
		}
		if graph[b] == nil {
			graph[b] = &ringVertex{}
		}
		graph[a].edges = append(graph[a].edges, ringEdge{graph[b], i})
		graph[b].edges = append(graph[b].edges, ringEdge{graph[a], i})
	}

	bridges := make([]bool, len(area.Lines))
	for _, v := range graph {
		if v.order == 0 {
			markBridges(v, bridges)
		}
	}

	kept := area.Lines[:0]
	for i, line := range area.Lines {
		if !bridges[i] {
			kept = append(kept, line)
		}
	}
	clear(area.Lines[len(kept):])
	area.Lines = kept
	return area
}

type ringEdge struct {
	to   *ringVertex
	line int
}

type ringVertex struct {
	edges      []ringEdge
	parent     *ringVertex
	incoming   int
	order, low int
}

// An undirected edge lies on a cycle exactly when it is not a bridge.
// Walk each component once, using parent links instead of recursion. A
// subtree whose lowest reachable discovery number exceeds its parent's
// has no other way back. Skip only the incoming edge, since two different
// ways between the same endpoints can themselves close a ring.
func markBridges(root *ringVertex, bridges []bool) {
	root.order, root.low, root.incoming = 1, 1, -1
	order := 1
	for v := root; v != nil; {
		if len(v.edges) == 0 {
			if parent := v.parent; parent != nil {
				bridges[v.incoming] = v.low > parent.order
				parent.low = min(parent.low, v.low)
			}
			v = v.parent
			continue
		}

		e := v.edges[0]
		v.edges = v.edges[1:]
		if e.line == v.incoming {
			continue
		}
		if e.to.order != 0 {
			v.low = min(v.low, e.to.order)
			continue
		}

		order++
		e.to.parent, e.to.incoming = v, e.line
		e.to.order, e.to.low = order, order
		v = e.to
	}
}
