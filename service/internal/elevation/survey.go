package elevation

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Survey is an immutable index of independent field observations. It has
// no raster input and grants no clearance for surfaces or access.
type Survey struct {
	load   planner.AccessLoad
	grades map[planner.WalkSpan]measurement
}

type measurement struct {
	start, end float64
	source     string
}

var surveyToken = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)
var surveySHA = regexp.MustCompile(`^[0-9a-f]{64}$`)

// OpenSurvey verifies a small, operator-reviewed field survey once before
// use. The digest pins the reviewed bytes. Only the operator can attest
// independent ground measurements and a single grade throughout each span.
func OpenSurvey(path, digest string, load planner.AccessLoad) (*Survey, error) {
	if load.ID <= 0 || !surveySHA.MatchString(load.SHA256) || !surveySHA.MatchString(digest) {
		return nil, errors.New("missing survey or map publication identity")
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	const maxSurvey = 4 << 20
	data, err := verified(root, filepath.Base(path), digest, maxSurvey)
	if err != nil {
		return nil, err
	}
	lines := strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n")
	s := &Survey{load: load, grades: make(map[planner.WalkSpan]measurement)}
	type vertex struct {
		way int64
		at  planner.Point
	}
	heights := make(map[vertex]float64)
	seen := make(map[planner.WalkSpan]bool)
	n := 0
	for line := range lines {
		n++
		if len(line) > 1024 {
			return nil, fmt.Errorf("survey line %d too long", n)
		}
		fields := strings.Split(line, "\t")
		if n == 1 {
			if len(fields) != 4 || fields[0] != "ground-grade-v1" || fields[1] != strconv.FormatInt(load.ID, 10) ||
				fields[2] != load.SHA256 || !surveyToken.MatchString(fields[3]) {
				return nil, errors.New("invalid survey header or different map publication")
			}
			continue
		}
		span, g, ok := surveyRecord(fields)
		if !ok {
			return nil, fmt.Errorf("invalid survey record at line %d", n)
		}
		key := planner.WalkSpan{WayID: span.WayID, From: physicalKey(span.From), To: physicalKey(span.To)}
		if key.From == key.To || seen[key] {
			return nil, fmt.Errorf("empty or duplicate survey stretch at line %d", n)
		}
		seen[key] = true
		for _, p := range []struct {
			at     planner.Point
			height float64
		}{{key.From, g.start}, {key.To, g.end}} {
			v := vertex{span.WayID, p.at}
			if h, known := heights[v]; known && h != p.height {
				return nil, fmt.Errorf("conflicting survey height at line %d", n)
			}
			heights[v] = p.height
		}
		g.source = fmt.Sprintf("%s#%d/%s", digest, n, g.source)
		s.grades[span] = g
	}
	if len(s.grades) == 0 {
		return nil, errors.New("empty survey")
	}
	return s, nil
}

func surveyRecord(fields []string) (planner.WalkSpan, measurement, bool) {
	var span planner.WalkSpan
	var g measurement
	if len(fields) != 8 || !surveyToken.MatchString(fields[7]) {
		return span, g, false
	}
	id, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != fields[0] {
		return span, g, false
	}
	span.WayID = id
	// Require round-trip decimals. Over-precise input must never silently
	// round onto a different surveyed vertex.
	for i, dst := range []*float64{&span.From.Latitude, &span.From.Longitude, &span.To.Latitude, &span.To.Longitude, &g.start, &g.end} {
		v, err := strconv.ParseFloat(fields[i+1], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || strconv.FormatFloat(v, 'f', -1, 64) != fields[i+1] {
			return span, g, false
		}
		*dst = v
	}
	g.source = fields[7]
	return span, g, validVertex(span.From) && validVertex(span.To) && span.From != span.To && !math.IsInf(g.end-g.start, 0)
}

// CheckWalkTerrain returns only exact directed grades. A separate mapped
// terrain check is still required even when every height is known.
func (s *Survey) CheckWalkTerrain(ctx context.Context, site planner.GroundSite, spans []planner.WalkSpan) (planner.WalkTerrain, error) {
	var empty planner.WalkTerrain
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if s == nil || s.load != site.Load || len(s.grades) == 0 {
		return empty, errors.New("ground survey unavailable for this map publication")
	}
	if err := validateWalk(site, spans); err != nil {
		return empty, err
	}
	out := planner.WalkTerrain{Site: site, Samples: make([]planner.WalkSample, len(spans))}
	for i, span := range spans {
		out.Samples[i].Span = span
		if g, ok := s.grades[span]; ok {
			out.Samples[i].Ground = &planner.GroundGrade{Load: s.load, Span: span, Source: g.source, StartMetres: &g.start, EndMetres: &g.end}
		}
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	return out, nil
}
