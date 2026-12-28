package accessload

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type runCopyTx struct {
	pgx.Tx
	t     *testing.T
	rows  map[string][][]any
	short string
}

func (tx *runCopyTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (tx *runCopyTx) CopyFrom(_ context.Context, table pgx.Identifier, cols []string, src pgx.CopyFromSource) (int64, error) {
	name := table[1]
	want := map[string][]string{"run_node": {"id", "lon", "lat"}, "run_road": {"id", "nodes"}}
	if table[0] != "pg_temp" || (want[name] != nil && !slices.Equal(cols, want[name])) {
		tx.t.Fatalf("unexpected COPY %v %v", table, cols)
	}
	var n int64
	refs := 0
	for src.Next() {
		row, err := src.Values()
		if err != nil {
			return 0, err
		}
		if name == "run_road" {
			refs += len(row[1].([]int64))
			if refs > maxRoadRefs && n > 0 {
				tx.t.Fatal("road copy exceeded reference budget")
			}
		}
		tx.rows[name] = append(tx.rows[name], slices.Clone(row))
		n++
	}
	if n > roadBatchSize {
		tx.t.Fatalf("%s copied %d rows at once", name, n)
	}
	if name == tx.short {
		n--
	}
	return n, src.Err()
}

func TestRunStaging(t *testing.T) {
	t.Parallel()
	var e constructed
	for i := int64(1); i <= roadBatchSize+1; i++ {
		e.nodes = append(e.nodes, osmNode{id: i, lon: 12, lat: 57})
		e.ways = append(e.ways, osmWay{id: i, nodes: []int64{i, 1, i}, tags: map[string]string{"highway": "service"}})
	}
	for i := 0; i < 2; i++ {
		e.ways[i].nodes = slices.Repeat([]int64{1, 2}, maxRoadRefs/4+1)
	}
	e.ways = append(e.ways, osmWay{id: 2000, nodes: []int64{1, 2}}, osmWay{id: 2001, nodes: []int64{2, 9999, 1}, tags: markedRoad})
	path := e.write(t)
	for _, short := range []string{"", "run_node", "run_road"} {
		tx := &runCopyTx{t: t, rows: map[string][][]any{}, short: short}
		ex, stops, walks, err := stageRoads(t.Context(), tx, path, nil)
		if short != "" {
			if err == nil {
				t.Fatalf("accepted short %s COPY", short)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		nodes, roads := tx.rows["run_node"], tx.rows["run_road"]
		if len(nodes) != len(e.nodes) || len(roads) != len(e.ways)-1 || stops != 0 || walks != int64(len(roads)) || ex.SkippedWays[SkipMissingNode] != 1 {
			t.Fatalf("nodes %d roads %d stops %d walks %d skips %v", len(nodes), len(roads), stops, walks, ex.SkippedWays)
		}
		for i, node := range nodes {
			if !slices.Equal(node, []any{e.nodes[i].id, float64(12), float64(57)}) {
				t.Fatalf("node %d: %v", i, node)
			}
		}
		for i, row := range roads {
			w := e.ways[i]
			if i == len(roads)-1 {
				w = e.ways[len(e.ways)-1]
			}
			if row[0] != w.id || !slices.Equal(row[1].([]int64), w.nodes) {
				t.Fatalf("road %d: %v", i, row)
			}
		}
	}
}
