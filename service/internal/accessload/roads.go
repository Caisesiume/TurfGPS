package accessload

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LoadFile stages stopping and walking evidence during the last digest-checked pass.
// The access-only Load API clears that evidence on a new publication.
func LoadFile(ctx context.Context, pool *pgxpool.Pool, path string, margin *SkipMargin, log *slog.Logger) (Record, error) {
	return load(ctx, pool, nil, path, margin, log)
}

const roadBatchSize = 1024

type roadBatch struct {
	rows     [][]any
	count    int64
	copyRows func([][]any) (int64, error)
}

func stageRoads(ctx context.Context, tx pgx.Tx, path string, log *slog.Logger) (*Extract, int64, int64, error) {
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE staged_stopping_way (way_id bigint NOT NULL, tags jsonb NOT NULL) ON COMMIT DROP;
CREATE TEMP TABLE staged_pedestrian_way (LIKE pg_temp.staged_stopping_way) ON COMMIT DROP`); err != nil {
		return nil, 0, 0, err
	}
	newBatch := func(name string) roadBatch {
		return roadBatch{copyRows: func(rows [][]any) (int64, error) {
			return tx.CopyFrom(ctx, pgx.Identifier{"pg_temp", name}, []string{"way_id", "tags"}, pgx.CopyFromRows(rows))
		}}
	}
	stops, walks := newBatch("staged_stopping_way"), newBatch("staged_pedestrian_way")
	ex, err := readFile(path, log, func(w osmpbf.Way) error {
		if err := stops.add(w); err != nil {
			return err
		}
		return walks.addWalk(w)
	})
	if err != nil {
		return nil, 0, 0, err
	}
	if err := stops.flush(); err != nil {
		return nil, 0, 0, err
	}
	if err := walks.flush(); err != nil {
		return nil, 0, 0, err
	}
	return ex, stops.count, walks.count, nil
}

// Preserve the key families consumed by StoppingRoadFromWay and the
// service road's own evidence. These raw tags cannot grant a stop.
// Even unreadable or empty qualifiers must survive to the planner.
// Without both a highway and some speed evidence a way cannot qualify.
func (b *roadBatch) add(w osmpbf.Way) error {
	if _, ok := w.Tags["highway"]; !ok {
		return nil
	}
	_, base := w.Tags["maxspeed"]
	_, forward := w.Tags["maxspeed:forward"]
	_, backward := w.Tags["maxspeed:backward"]
	if !base && !forward && !backward {
		return nil
	}
	tags := make(map[string]string)
	for key, value := range w.Tags {
		family, _, _ := strings.Cut(key, ":")
		switch family {
		case "highway", "maxspeed", "expressway", "motorroad":
		case "service", "parking", "stopping", "amenity", "access", "vehicle", "motor_vehicle", "motorcar":
			if w.Tags["highway"] != "service" {
				continue
			}
		default:
			if w.Tags["highway"] != "service" || !osmpbf.LevelTag(key) {
				continue
			}
		}
		if !utf8.ValidString(key) || !utf8.ValidString(value) {
			return errors.New("invalid UTF-8 in stopping evidence")
		}
		tags[key] = value
	}
	return b.queue(w.ID, tags)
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

func (b *roadBatch) queue(id int64, tags map[string]string) error {
	b.rows = append(b.rows, []any{id, tags})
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
		return fmt.Errorf("staged %d of %d ways", n, len(b.rows))
	}
	clear(b.rows)
	b.rows = b.rows[:0]
	return nil
}
