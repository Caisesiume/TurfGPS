package accessload

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LoadFile stages road geometry, stopping and walking evidence during the last digest-checked pass.
// The access-only Load API clears that evidence on a new publication.
func LoadFile(ctx context.Context, pool *pgxpool.Pool, path string, margin *SkipMargin, log *slog.Logger) (Record, error) {
	return load(ctx, pool, nil, path, margin, log)
}

const (
	roadBatchSize = 1024
	maxRoadRefs   = 64 * 1024
)

type roadBatch struct {
	parking     map[int64]parkingNode
	parkingRefs int
	rows        [][]any
	count       int64
	copyRows    func([][]any) (int64, error)
}

type parkingNode struct {
	ID         int64   `json:"id"`
	Latitude   float64 `json:"latitude"`
	Longitude  float64 `json:"longitude"`
	Restricted bool    `json:"restricted"`
}

// Keep only parking points across the node/way boundary. Restricted points
// must survive too, so a service stop cannot replace them at the same point.
func (b *roadBatch) rememberParking(n osmpbf.Node) error {
	if n.Tags["amenity"] != "parking" {
		return nil
	}
	if b.parking == nil {
		b.parking = make(map[int64]parkingNode)
	}
	if _, exists := b.parking[n.ID]; exists {
		return fmt.Errorf("duplicate parking node %d", n.ID)
	}
	b.parking[n.ID] = parkingNode{n.ID, n.Latitude, n.Longitude, parkingRestricted(n.Tags)}
	return nil
}

// Only the restriction bit survives publication. Do not silently discard
// bans, barriers, level evidence or uninterpreted feature combinations.
func parkingRestricted(tags map[string]string) bool {
	v, _ := valuesOf(tags)
	if siteMarked(v) {
		return true
	}
	for k, value := range tags {
		switch k {
		case "amenity", "name", "ref", "operator", "source", "wikidata", "capacity", "lit", "fee":
		case "parking":
			if value != "surface" {
				return true
			}
		default:
			if !slices.Contains(Keys[:], k) {
				return true
			}
		}
	}
	return false
}

func stageRoads(ctx context.Context, tx pgx.Tx, path string, log *slog.Logger) (*Extract, int64, int64, error) {
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE staged_pedestrian_way (way_id bigint NOT NULL, tags jsonb NOT NULL) ON COMMIT DROP;
CREATE TEMP TABLE staged_stopping_way (LIKE pg_temp.staged_pedestrian_way, parking_nodes jsonb NOT NULL) ON COMMIT DROP;
CREATE TEMP TABLE run_node (id bigint NOT NULL, lon double precision NOT NULL, lat double precision NOT NULL) ON COMMIT DROP;
CREATE TEMP TABLE run_road (id bigint NOT NULL, nodes bigint[] NOT NULL) ON COMMIT DROP`); err != nil {
		return nil, 0, 0, err
	}
	newBatch := func(name string, cols ...string) roadBatch {
		return roadBatch{copyRows: func(rows [][]any) (int64, error) {
			return tx.CopyFrom(ctx, pgx.Identifier{"pg_temp", name}, cols, pgx.CopyFromRows(rows))
		}}
	}
	stops := newBatch("staged_stopping_way", "way_id", "tags", "parking_nodes")
	walks := newBatch("staged_pedestrian_way", "way_id", "tags")
	nodes := newBatch("run_node", "id", "lon", "lat")
	roads := newBatch("run_road", "id", "nodes")
	// Nodes precede ways. Stream them all so untagged roads need no
	// extract-wide coordinate map. Keep even incomplete highway references
	// so publication can flag unknown branches at every incident node.
	refs := 0
	ex, err := readFile(path, log, func(n osmpbf.Node) error {
		if err := stops.rememberParking(n); err != nil {
			return err
		}
		return nodes.queue(n.ID, n.Longitude, n.Latitude)
	}, func(w osmpbf.Way) error {
		if _, ok := w.Tags["highway"]; !ok {
			return nil
		}
		// Bound retained references as well as rows, allowing one large way.
		if len(roads.rows) == 0 {
			refs = 0
		}
		if refs+len(w.Nodes) > maxRoadRefs {
			if err := roads.flush(); err != nil {
				return err
			}
			refs = 0
		}
		refs += len(w.Nodes)
		if err := roads.queue(w.ID, w.Nodes); err != nil {
			return err
		}
		if err := stops.add(w); err != nil {
			return err
		}
		return walks.addWalk(w)
	})
	if err != nil {
		return nil, 0, 0, err
	}
	for _, b := range []*roadBatch{&nodes, &roads, &stops, &walks} {
		if err := b.flush(); err != nil {
			return nil, 0, 0, err
		}
	}
	return ex, stops.count, walks.count, nil
}

// Preserve the key families consumed by StoppingRoadFromWay and the
// service road's own evidence. These raw tags cannot grant a stop.
// Even unreadable or empty qualifiers must survive to the planner.
// Parking on a speedless highway can veto a service stop at the same
// coordinate on another visit, even though the highway cannot qualify.
func (b *roadBatch) add(w osmpbf.Way) error {
	if _, ok := w.Tags["highway"]; !ok {
		return nil
	}
	parking := []parkingNode{} // [] is checked absence, NULL is legacy.
	var seen map[int64]bool
	for _, id := range w.Nodes {
		if p, ok := b.parking[id]; ok && !seen[id] {
			if seen == nil {
				seen = make(map[int64]bool)
			}
			seen[id] = true
			parking = append(parking, p)
		}
	}
	if len(parking) == 0 {
		_, base := w.Tags["maxspeed"]
		_, forward := w.Tags["maxspeed:forward"]
		_, backward := w.Tags["maxspeed:backward"]
		if !base && !forward && !backward {
			return nil
		}
	}
	if b.parkingRefs+len(parking) > maxRoadRefs {
		if err := b.flush(); err != nil {
			return err
		}
	}
	b.parkingRefs += len(parking)
	keepStopTags := w.Tags["highway"] == "service" || len(parking) > 0
	tags := make(map[string]string)
	for key, value := range w.Tags {
		family, _, _ := strings.Cut(key, ":")
		switch family {
		case "highway", "maxspeed", "expressway", "motorroad":
		case "service", "parking", "stopping", "amenity", "access", "vehicle", "motor_vehicle", "motorcar":
			if !keepStopTags {
				continue
			}
		case "barrier", "restriction":
			if len(parking) == 0 {
				continue
			}
		default:
			if !keepStopTags || !osmpbf.LevelTag(key) {
				continue
			}
		}
		if !utf8.ValidString(key) || !utf8.ValidString(value) {
			return errors.New("invalid UTF-8 in stopping evidence")
		}
		tags[key] = value
	}
	return b.queue(w.ID, tags, parking)
}

// Paths without speed or access tags still need a positive way lookup.
// Older pedestrian publications omitted level tags, so absence is unknown.
func (b *roadBatch) addWalk(w osmpbf.Way) error {
	if _, highway := w.Tags["highway"]; !highway {
		return nil
	}
	tags := make(map[string]string)
	for key, value := range w.Tags {
		if !utf8.ValidString(key) {
			return errors.New("invalid UTF-8 in pedestrian way key")
		}
		if key != "highway" && !osmpbf.PedestrianTag(key) && !osmpbf.WalkingSurfaceTag(key) && !osmpbf.LevelTag(key) {
			continue
		}
		if !utf8.ValidString(value) {
			return errors.New("invalid UTF-8 in pedestrian evidence")
		}
		tags[key] = value
	}
	return b.queue(w.ID, tags)
}

func (b *roadBatch) queue(row ...any) error {
	b.rows = append(b.rows, row)
	b.count++
	if len(b.rows) == roadBatchSize {
		return b.flush()
	}
	return nil
}

func (b *roadBatch) flush() error {
	if len(b.rows) == 0 {
		return nil
	}
	n, err := b.copyRows(b.rows)
	if err != nil {
		return err
	}
	if n != int64(len(b.rows)) {
		return fmt.Errorf("staged %d of %d rows", n, len(b.rows))
	}
	clear(b.rows)
	b.parkingRefs = 0
	b.rows = b.rows[:0]
	return nil
}
