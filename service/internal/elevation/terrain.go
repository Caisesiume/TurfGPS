package elevation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Clearance is trusted independent evidence for the entire route including
// surrounding crossings, gates, access areas and changes between vertices.
// Site includes the car position, driving way, stop feature and map load.
// Never populate these checks from route success or point density.
type Clearance struct {
	Site             planner.GroundSite
	Drivable         bool
	Outbound, Return Direction
}

// Direction identifies the record that checked a single traversal. A
// missing direction is the zero value and cannot contribute any verdict.
type Direction struct {
	Source                string
	Connected, AreasClear bool
	Structures            planner.StructureResult
	Barriers              planner.BarrierResult
	Steps                 []Step
}

// Surface is a verified uniform material for the whole stretch. A plain
// way tag alone cannot supply it. Leave it empty for unknown or mixed.
type Step struct {
	Span    planner.WalkSpan
	Surface string
}

type Terrain struct {
	load   planner.AccessLoad
	grades *Survey
	paths  map[planner.GroundSite][]Clearance
}

func (d Direction) empty() bool {
	return len(d.Steps) == 0 && d.Source == "" && !d.Connected && !d.AreasClear && d.Structures == 0 && d.Barriers == 0
}

func (d Direction) matches(spans []planner.WalkSpan, back bool) bool {
	if len(d.Steps) != len(spans) || strings.TrimSpace(d.Source) == "" {
		return false
	}
	for i, s := range spans {
		j := i
		if back {
			j = len(spans) - 1 - i
			s.From, s.To = s.To, s.From
		}
		if d.Steps[j].Span != s {
			return false
		}
	}
	return true
}

func (c Clearance) spans() []planner.WalkSpan {
	steps := c.Outbound.Steps
	if len(steps) == 0 {
		steps = c.Return.Steps
	}
	spans := make([]planner.WalkSpan, len(steps))
	for i, step := range steps {
		s := step.Span
		if len(c.Outbound.Steps) == 0 {
			s.From, s.To = s.To, s.From
			spans[len(steps)-1-i] = s
		} else {
			spans[i] = s
		}
	}
	return spans
}

// NewTerrain freezes a snapshot for one publication. Reject duplicate
// records instead of selecting whichever clearance was loaded first.
// A nil survey means no grades. An unavailable configured source must
// abort construction at the caller, never be treated as an empty survey.
func NewTerrain(load planner.AccessLoad, grades *Survey, records []Clearance) (*Terrain, error) {
	if load.ID <= 0 || !surveySHA.MatchString(load.SHA256) || grades != nil && grades.load != load {
		return nil, errors.New("invalid or mismatched terrain publication")
	}
	t := &Terrain{load: load, grades: grades, paths: make(map[planner.GroundSite][]Clearance)}
	for i, c := range records {
		path := c.spans()
		if c.Site.Load != load || validateWalk(c.Site, path) != nil ||
			!c.Outbound.empty() && !c.Outbound.matches(path, false) ||
			!c.Return.empty() && !c.Return.matches(path, true) {
			return nil, fmt.Errorf("invalid terrain clearance %d", i)
		}
		if t.find(c.Site, path) != nil {
			return nil, fmt.Errorf("duplicate terrain clearance %d", i)
		}
		c.Outbound.Steps = slices.Clone(c.Outbound.Steps)
		c.Return.Steps = slices.Clone(c.Return.Steps)
		t.paths[c.Site] = append(t.paths[c.Site], c)
	}
	return t, nil
}

func (t *Terrain) find(site planner.GroundSite, spans []planner.WalkSpan) *Clearance {
	records := t.paths[site]
	for i, c := range records {
		if c.Outbound.matches(spans, false) || c.Return.matches(spans, true) {
			return &records[i]
		}
	}
	return nil
}

// MappedApproaches supplies recorded geometry only. The planner still
// checks the engine trace, permissions, terrain and all walking costs.
func (t *Terrain) MappedApproaches(ctx context.Context, site planner.GroundSite) ([]planner.MappedApproach, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if t == nil || t.load != site.Load {
		return nil, errors.New("approach publication changed")
	}
	var out []planner.MappedApproach
	for _, c := range t.paths[site] {
		if c.Outbound.empty() || c.Return.empty() || !c.Outbound.Connected || !c.Return.Connected {
			continue
		}
		a := planner.MappedApproach{Site: c.Site, Outbound: c.spans(), Return: make([]planner.WalkSpan, len(c.Return.Steps))}
		for i, s := range c.Return.Steps {
			a.Return[i] = s.Span
		}
		out = append(out, a)
	}
	return out, nil
}

// CheckWalkTerrain retains confirmed exclusions even if another check
// is unresolved. The planner verifies distances, grade continuity,
// thresholds and both routed traces independently.
func (t *Terrain) CheckWalkTerrain(ctx context.Context, site planner.GroundSite, spans []planner.WalkSpan) (planner.WalkTerrain, error) {
	var empty planner.WalkTerrain
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if t == nil || t.load != site.Load {
		return empty, errors.New("terrain publication changed")
	}
	var out planner.WalkTerrain
	if t.grades != nil {
		var err error
		out, err = t.grades.CheckWalkTerrain(ctx, site, spans)
		if err != nil {
			return empty, err
		}
	} else {
		if err := validateWalk(site, spans); err != nil {
			return empty, err
		}
		out = planner.WalkTerrain{Site: site, Samples: make([]planner.WalkSample, len(spans))}
		for i, s := range spans {
			out.Samples[i].Span = s
		}
	}
	if c := t.find(site, spans); c != nil {
		c.apply(&out)
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	return out, nil
}

func (c Clearance) apply(out *planner.WalkTerrain) {
	f, r := c.Outbound, c.Return
	out.Drivable = c.Drivable
	out.Connected = f.Connected && r.Connected
	out.AreasClear = f.AreasClear && r.AreasClear
	switch {
	case f.Structures == planner.LevelsSeparated || r.Structures == planner.LevelsSeparated:
		out.Structures = planner.LevelsSeparated
	case f.Structures == planner.StructuresClear && r.Structures == planner.StructuresClear:
		out.Structures = planner.StructuresClear
	}
	switch {
	case f.Barriers == planner.BarrierBetween || r.Barriers == planner.BarrierBetween:
		out.Barriers = planner.BarrierBetween
	case f.Barriers == planner.BarriersClear && r.Barriers == planner.BarriersClear:
		out.Barriers = planner.BarriersClear
	}
	if f.empty() || r.empty() {
		return
	}
	out.KnownSurface = true
	complete := true
	materials := make(map[planner.WalkSpan]string, len(out.Samples))
	for i, s := range out.Samples {
		material := f.Steps[i].Surface
		// Treat both spellings of a seam as one physical stretch for
		// conflict detection only. Route and grade lookup stay exact.
		key := planner.WalkSpan{WayID: s.Span.WayID, From: physicalKey(s.Span.From), To: physicalKey(s.Span.To)}
		prior, seen := materials[key]
		if strings.TrimSpace(material) == "" || material != r.Steps[len(out.Samples)-1-i].Surface || seen && prior != material {
			out.KnownSurface = false
		} else {
			materials[key] = material
			materials[planner.WalkSpan{WayID: key.WayID, From: key.To, To: key.From}] = material
		}
		if s.Ground == nil || i > 0 && (out.Samples[i-1].Ground == nil || *out.Samples[i-1].Ground.EndMetres != *s.Ground.StartMetres) {
			complete = false
		}
	}
	if out.KnownSurface {
		for i := range out.Samples {
			out.Samples[i].Surface = f.Steps[i].Surface
		}
	}
	out.CompleteProfile = complete && out.KnownSurface && out.Drivable && out.Connected &&
		out.AreasClear && out.Structures == planner.StructuresClear && out.Barriers == planner.BarriersClear
}
