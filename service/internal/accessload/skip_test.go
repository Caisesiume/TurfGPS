package accessload

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
)

// ADR-0009 (the Owner's decision on PR #306): an area the reader cannot take
// whole is skipped with one warning, and the load continues. Its area is not
// stored; every way carrying a key keeps its own marking in access_way. These
// tests read constructed extracts (oldstyle_test.go) through ReadFile, as
// `turfgps load-access-markings` reads the file it is given, and count the
// warnings it logs.

// warning is one record a read logged, its attributes by key.
type warning struct {
	level slog.Level
	attrs map[string]slog.Value
}

// recording keeps every record a read logs.
type recording struct {
	mu      sync.Mutex
	records []warning
}

func (h *recording) Enabled(context.Context, slog.Level) bool { return true }

func (h *recording) Handle(_ context.Context, r slog.Record) error {
	w := warning{level: r.Level, attrs: map[string]slog.Value{}}

	r.Attrs(func(a slog.Attr) bool {
		w.attrs[a.Key] = a.Value

		return true
	})

	h.mu.Lock()
	defer h.mu.Unlock()

	h.records = append(h.records, w)

	return nil
}

func (h *recording) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *recording) WithGroup(string) slog.Handler { return h }

// readLogged reads the extract at path and returns what it logged.
func readLogged(path string) (*Extract, []warning, error) {
	h := &recording{}

	ex, err := ReadFile(path, slog.New(h))

	return ex, h.records, err
}

// skipWant is the one warning a case must log: the area, why and the member.
type skipWant struct {
	typ    string
	id     int64
	reason SkipReason
	member int64
}

// holdSkipped holds a read to ADR-0009 for one area: the extract is read, the
// area is not among those read, the count of areas read is the areas read, and
// exactly one record was logged, a warning naming the area, the reason and the
// member, and no coordinate; the reason is counted once and nothing else is.
func holdSkipped(t *testing.T, name string, ex *Extract, logged []warning, err error, want skipWant) {
	t.Helper()

	if err != nil {
		t.Errorf("%s: the extract is refused, want it read with %s %d skipped: %v", name, want.typ, want.id, err)

		return
	}

	typ := byte('r')
	if want.typ == "way" {
		typ = 'w'
	}

	if slices.ContainsFunc(ex.Areas, func(a Area) bool { return a.Type == typ && a.ID == want.id }) {
		t.Errorf("%s: %s %d is read as an area, want it skipped and not stored", name, want.typ, want.id)
	}

	if ex.AreaFeatures != int64(len(ex.Areas)) {
		t.Errorf("%s: %d area features are counted for %d areas read, so the writer would refuse the load", name, ex.AreaFeatures, len(ex.Areas))
	}

	if !maps.Equal(ex.Skipped, map[SkipReason]int64{want.reason: 1}) {
		t.Errorf("%s: the skipped areas are counted as %v, want %s once", name, ex.Skipped, want.reason)
	}

	if len(logged) != 1 {
		t.Errorf("%s: the read logged %d records, want exactly one warning: %+v", name, len(logged), logged)

		return
	}

	w := logged[0]
	if w.level != slog.LevelWarn {
		t.Errorf("%s: the record is logged at %s, want WARN", name, w.level)
	}

	for key, v := range map[string]any{"osm_type": want.typ, "osm_id": want.id, "reason": string(want.reason), "member": want.member} {
		if got, ok := w.attrs[key]; !ok || got.Any() != v {
			t.Errorf("%s: the warning's %s is %v, want %v", name, key, got, v)
		}
	}

	for key, v := range w.attrs {
		if v.Kind() == slog.KindFloat64 || strings.Contains(v.String(), "57.1") || strings.Contains(v.String(), "11.70") {
			t.Errorf("%s: the warning's %s is %v, which carries a coordinate", name, key, v)
		}
	}
}

// holdMarked holds that way id is read into access_way carrying key=value.
func holdMarked(t *testing.T, name string, ex *Extract, id int64, key, value string) {
	t.Helper()

	if ex == nil {
		return
	}

	i := slices.IndexFunc(ex.Ways, func(w Way) bool { return w.ID == id })
	if i < 0 {
		t.Errorf("%s: way %d is not read among the ways carrying an access key, want it in access_way with its own marking", name, id)

		return
	}

	if got := ex.Ways[i].Values[slices.Index(Keys[:], key)]; got == nil || *got != value {
		t.Errorf("%s: way %d is read with %s=%v, want %s", name, id, key, got, value)
	}
}

// TestAnAreaThatCannotBeReadWholeIsSkippedWithAWarning holds ADR-0009 for each
// class of area #253's reader could not take whole and failed the load on: an
// area relation carrying a key that names a relation, names no way, names a
// way the file does not hold, names a way one of whose nodes the file does not
// hold, names a way of one node, or names ways that do not close into rings,
// and a closed way too short to enclose anything. Each case's member way 1
// carries access=private and no highway key. The same extract made whole is
// read with the area drawn and nothing logged, so the warning is the class's.
func TestAnAreaThatCannotBeReadWholeIsSkippedWithAWarning(t *testing.T) {
	t.Parallel()

	marked := map[int]map[string]string{1: {"access": "private"}}
	carrying := map[string]string{"type": "multipolygon", "access": "private"}

	extra := func(e constructed, c int, nodes ...int64) constructed {
		e.ways = append(slices.Clone(e.ways), osmWay{id: way301(c, 4), nodes: nodes, tags: map[string]string{"note": note301}})

		return e
	}

	for _, tc := range []struct {
		name          string
		c             int
		whole, broken constructed
		want          skipWant
	}{
		{
			"a multipolygon naming a relation",
			22,
			ringCase(22, carrying, []int{1, 2}, marked),
			func() constructed {
				e := ringCase(22, nil, nil, marked)
				e.rels = []osmRelation{
					{id: rel301(22), tags: carrying, ways: []int64{way301(22, 1), way301(22, 2)}, relations: []int64{rel301(23)}},
					{id: rel301(23), tags: map[string]string{"type": "collection"}, ways: []int64{way301(22, 3)}},
				}

				return e
			}(),
			skipWant{"relation", rel301(22), SkipRelationMember, rel301(23)},
		},
		{
			"a multipolygon naming no way",
			24,
			ringCase(24, carrying, []int{1, 2}, marked),
			ringCase(24, carrying, nil, marked),
			skipWant{"relation", rel301(24), SkipNoWay, 0},
		},
		{
			"a multipolygon naming a way the file does not hold",
			25,
			ringCase(25, carrying, []int{1, 2}, marked),
			func() constructed {
				e := ringCase(25, carrying, []int{1, 2}, marked)
				e.ways = slices.DeleteFunc(e.ways, func(w osmWay) bool { return w.id == way301(25, 2) })

				return e
			}(),
			skipWant{"relation", rel301(25), SkipMissingWay, way301(25, 2)},
		},
		{
			"a multipolygon whose ways do not close into rings",
			26,
			ringCase(26, carrying, []int{1, 2}, marked),
			ringCase(26, carrying, []int{1}, marked),
			skipWant{"relation", rel301(26), SkipRingNotClosed, 0},
		},
		{
			"a multipolygon naming a way of one node",
			27,
			extra(ringCase(27, carrying, []int{1, 2}, marked), 27, node301(27, 1)),
			extra(ringCase(27, carrying, []int{1, 2, 4}, marked), 27, node301(27, 1)),
			skipWant{"relation", rel301(27), SkipDegenerateRing, way301(27, 4)},
		},
		{
			"a multipolygon naming a way whose node the file does not hold",
			28,
			extra(ringCase(28, carrying, []int{1, 2}, marked), 28, node301(28, 1), node301(28, 9)),
			extra(ringCase(28, carrying, []int{1, 2, 4}, marked), 28, node301(28, 1), node301(28, 9)),
			skipWant{"relation", rel301(28), SkipMissingNode, way301(28, 4)},
		},
	} {
		ex, logged, err := readLogged(tc.whole.write(t))
		if err != nil || len(logged) != 0 || !slices.ContainsFunc(ex.Areas, func(a Area) bool { return a.Type == 'r' && a.ID == tc.want.id }) {
			t.Fatalf("%s: the premise does not hold: the extract made whole is not read with relation %d drawn and nothing logged: %v, %+v", tc.name, tc.want.id, err, logged)
		}

		ex, logged, err = readLogged(tc.broken.write(t))
		holdSkipped(t, tc.name, ex, logged, err, tc.want)
		holdMarked(t, tc.name, ex, way301(tc.c, 1), "access", "private")
	}

	t.Run("a closed way of two distinct nodes", func(t *testing.T) {
		t.Parallel()

		closed := func(nodes ...int) constructed {
			e := ringCase(29, nil, nil, nil)
			w := osmWay{id: way301(29, 4), tags: map[string]string{"note": note301, "access": "private"}}

			for _, n := range nodes {
				w.nodes = append(w.nodes, node301(29, n))
			}

			e.ways = append(e.ways, w)

			return e
		}

		ex, logged, err := readLogged(closed(1, 2, 3, 1).write(t))
		if err != nil || len(logged) != 0 || !slices.ContainsFunc(ex.Areas, func(a Area) bool { return a.Type == 'w' && a.ID == way301(29, 4) }) {
			t.Fatalf("the premise does not hold: a closed way of three distinct nodes is not read as an area with nothing logged: %v, %+v", err, logged)
		}

		ex, logged, err = readLogged(closed(1, 2, 1).write(t))
		holdSkipped(t, "a closed way of two distinct nodes", ex, logged, err, skipWant{"way", way301(29, 4), SkipDegenerateRing, way301(29, 4)})
		holdMarked(t, "a closed way of two distinct nodes", ex, way301(29, 4), "access", "private")
	})
}
