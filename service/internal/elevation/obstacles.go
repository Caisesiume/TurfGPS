package elevation

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/peterstace/simplefeatures/geom"
	"github.com/peterstace/simplefeatures/rtree"
)

// Obstacles is independent of the stop and walking reviews. A clear
// intersection test can only preserve a review, never grant clearance.
type Obstacles struct {
	load      planner.AccessLoad
	features  []obstacle
	index     *rtree.RTree
	crossings map[crossing]bool
}

type obstacle struct {
	kind, source string
	shape        geom.Geometry
}

type crossing struct {
	source string
	span   planner.WalkSpan
}

// OpenObstacles validates the entire pinned vector file before publication.
// Coverage is a positive, independently reviewed claim. An empty map,
// partial inventory or clipped linework must never supply that claim.
func OpenObstacles(path, digest string, load planner.AccessLoad) (*Obstacles, error) {
	if load.ID <= 0 || !surveySHA.MatchString(load.SHA256) || !surveySHA.MatchString(digest) {
		return nil, errors.New("invalid obstacle publication identity")
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	data, err := verified(root, filepath.Base(path), digest, maxClearanceBytes)
	if err != nil {
		return nil, err
	}
	header, rest, _ := strings.Cut(string(data), "\n")
	h := strings.Split(header, "\t")
	if len(h) != 4 || h[0] != "obstacles-v1" || h[1] != strconv.FormatInt(load.ID, 10) || h[2] != load.SHA256 {
		return nil, errors.New("invalid obstacle header or different map publication")
	}
	count := clearanceID(h[3], 32)
	if count == 0 || count > 4096 || int64(strings.Count(strings.TrimSuffix(rest, "\n"), "\n")+1) != count {
		return nil, errors.New("incomplete or excess obstacle publication")
	}
	o := &Obstacles{load: load, crossings: make(map[crossing]bool)}
	ids := make(map[string]bool)
	barriers := make(map[string]geom.Geometry)
	var items []rtree.BulkItem
	covered := false
	for i, line := range strings.Split(strings.TrimSuffix(rest, "\n"), "\n") {
		f := strings.SplitN(line, "\t", 9)
		bad := fmt.Errorf("invalid obstacle record at line %d", i+2)
		if len(f) < 3 || !surveyToken.MatchString(f[1]) || ids[f[1]] {
			return nil, bad
		}
		ids[f[1]] = true
		if f[0] == "crossing" {
			if len(f) != 8 || !o.addCrossing(f) {
				return nil, bad
			}
			continue
		}
		if len(f) != 3 || (f[0] != "coverage" && f[0] != "barrier" && f[0] != "unknown") {
			return nil, bad
		}
		shape, ok := obstacleShape(f[2])
		if !ok {
			return nil, bad
		}
		switch f[0] {
		case "coverage":
			if !shape.IsPolygon() {
				return nil, bad
			}
			covered = true
		case "barrier":
			barriers[f[1]] = shape
		}
		box, _ := shape.Envelope().AsBox()
		items = append(items, rtree.BulkItem{Box: box, RecordID: len(o.features)})
		o.features = append(o.features, obstacle{f[0], f[1], shape})
	}
	if !covered {
		return nil, errors.New("missing obstacle coverage")
	}
	for c := range o.crossings {
		g, ok := barriers[c.source]
		if !ok || !geom.Intersects(g, vectorLink(c.span)) {
			return nil, errors.New("crossing does not match obstacle")
		}
	}
	o.index = rtree.BulkLoad(items)
	return o, nil
}

func obstacleShape(wkt string) (geom.Geometry, bool) {
	// Reject composite and nested collections before invoking the parser.
	kind, _, _ := strings.Cut(wkt, "(")
	switch strings.TrimSpace(kind) {
	case "LINESTRING", "POLYGON", "POINT":
	default:
		return geom.Geometry{}, false
	}
	g, err := geom.UnmarshalWKT(wkt)
	if err != nil || g.IsEmpty() || g.CoordinatesType() != geom.DimXY {
		return geom.Geometry{}, false
	}
	lo, hi, ok := g.Envelope().MinMaxXYs()
	return g, ok && obstacleXY(lo.X, lo.Y) && obstacleXY(hi.X, hi.Y) && hi.X-lo.X < 180
}

// Crossing reviews and WKT must use the same unambiguous planar domain.
func obstacleXY(lon, lat float64) bool {
	return math.Abs(lon) < 180 && math.Abs(lat) < 90
}

func (o *Obstacles) addCrossing(f []string) bool {
	a, ok := clearancePoint(f[4], f[5])
	b, valid := clearancePoint(f[6], f[7])
	way := clearanceID(f[3], 64)
	if !ok || !valid || way == 0 || a == b ||
		!obstacleXY(a.Longitude, a.Latitude) || !obstacleXY(b.Longitude, b.Latitude) ||
		math.Abs(a.Longitude-b.Longitude) >= 180 {
		return false
	}
	c := crossing{f[2], planner.WalkSpan{WayID: way, From: a, To: b}}
	if o.crossings[c] {
		return false
	}
	o.crossings[c] = true
	c.span.From, c.span.To = b, a
	o.crossings[c] = true
	return true
}

func vectorLink(s planner.WalkSpan) geom.Geometry {
	a, b := s.From, s.To
	if a == b {
		return geom.NewPointXY(a.Longitude, a.Latitude).AsGeometry()
	}
	return geom.NewLineStringXY(a.Longitude, a.Latitude, b.Longitude, b.Latitude).AsGeometry()
}

// Query the entire segment, including both endpoints. A hole or even
// tangency to the boundary breaks coverage. As in GroundGeometry,
// decimal contact lost within one floating point step cannot prove a gap.
func (o *Obstacles) check(s planner.WalkSpan) planner.BarrierResult {
	if !validVertex(s.From) || !validVertex(s.To) || math.Abs(s.From.Longitude-s.To.Longitude) >= 180 {
		return 0
	}
	link := vectorLink(s)
	box, _ := link.Envelope().AsBox()
	step := math.Nextafter(360, math.Inf(1)) - 360
	box.MinX -= step
	box.MinY -= step
	box.MaxX += step
	box.MaxY += step
	var covered, blocked, unknown bool
	err := o.index.RangeSearch(box, func(i int) error {
		f := o.features[i]
		if f.kind == "coverage" {
			if !covered && geom.Intersects(f.shape, link) {
				d, ok := geom.Distance(f.shape.Boundary(), link)
				covered = ok && d > step
			}
			return nil
		}
		if o.crossings[crossing{f.source, s}] {
			return nil
		}
		if geom.Intersects(f.shape, link) && f.kind == "barrier" {
			blocked = true
		} else if d, ok := geom.Distance(f.shape, link); !ok || d <= step {
			unknown = true
		}
		return nil
	})
	if err != nil {
		return 0
	}
	if blocked {
		return planner.BarrierBetween
	}
	if !covered || unknown {
		return 0
	}
	return planner.BarriersClear
}

// CheckGround applies the same-load vectors to the actual stop and Turf
// target. A direct link has no walking way and can never use a crossing.
func (o *Obstacles) CheckGround(base planner.CheckGround) planner.CheckGround {
	return func(ctx context.Context, site planner.GroundSite) (planner.GroundEvidence, error) {
		if o == nil || o.load != site.Load || base == nil {
			return planner.GroundEvidence{}, errors.New("ground obstacle publication changed")
		}
		g, err := base(ctx, site)
		if err != nil || g.Site != site || g.Barriers != planner.BarriersClear {
			return g, err
		}
		g.Barriers = o.check(planner.WalkSpan{From: site.Stop.At, To: site.Target})
		// At a coincident point a conflicting obstacle cannot establish
		// which side the stop occupies. There is no leg to route.
		if g.Barriers == planner.BarrierBetween && site.Stop.At == site.Target {
			return planner.GroundEvidence{}, nil
		}
		return g, ctx.Err()
	}
}

type checkedWalks struct {
	planner.MappedWalkProvider
	obstacles *Obstacles
}

// CheckWalks retains the independently reviewed approaches. The planner
// submits the full retraced path, including any mapped endpoint extensions.
func (o *Obstacles) CheckWalks(base planner.MappedWalkProvider) planner.MappedWalkProvider {
	if o == nil || base == nil {
		return nil
	}
	return checkedWalks{base, o}
}

func (w checkedWalks) CheckWalkTerrain(ctx context.Context, site planner.GroundSite, spans []planner.WalkSpan) (planner.WalkTerrain, error) {
	if w.obstacles.load != site.Load {
		return planner.WalkTerrain{}, errors.New("walking obstacle publication changed")
	}
	v, err := w.MappedWalkProvider.CheckWalkTerrain(ctx, site, spans)
	if err != nil || v.Site != site || v.Barriers == planner.BarrierBetween {
		return v, err
	}
	for _, span := range spans {
		if err := ctx.Err(); err != nil {
			return planner.WalkTerrain{}, err
		}
		result := w.obstacles.check(span)
		if result != planner.BarriersClear {
			v.CompleteProfile = false
			v.Barriers = result
			if result == planner.BarrierBetween {
				break
			}
		}
	}
	return v, nil
}
