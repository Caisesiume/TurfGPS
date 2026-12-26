package planner

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// PedestrianWayBatch contains complete way evidence for the requested
// IDs from one publication. A missing row is not an unmarked highway.
type PedestrianWayBatch struct {
	Load AccessLoad
	Ways map[int64]osmpbf.Way
}

type PedestrianWaySource interface {
	PedestrianWays(context.Context, AccessLoad, []int64) (PedestrianWayBatch, error)
}

// CheckWays checks one directed trace in visit order. Call independently
// for the return path. These results establish only the way-level part of
// FR-075. They cannot establish connectivity, terrain, gate or area access.
func (p PedestrianPath) CheckWays(ctx context.Context, load AccessLoad, source PedestrianWaySource) ([]PedestrianWay, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if source == nil || load.ID <= 0 || load.SHA256 == "" || len(p.Edges) == 0 {
		return nil, fmt.Errorf("%w: missing pedestrian trace, source or publication", ErrAccessUnchecked)
	}
	ids := make([]int64, 0, len(p.Edges))
	seen := make(map[int64]bool)
	for _, edge := range p.Edges {
		if edge.WayID <= 0 {
			return nil, fmt.Errorf("%w: unnamed pedestrian edge", ErrAccessUnchecked)
		}
		if !seen[edge.WayID] {
			ids = append(ids, edge.WayID)
			seen[edge.WayID] = true
		}
	}
	batch, err := source.PedestrianWays(ctx, load, ids)
	if err != nil {
		return nil, fmt.Errorf("%w: pedestrian ways: %w", ErrAccessUnchecked, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if batch.Load != load {
		return nil, fmt.Errorf("%w: pedestrian way publication changed", ErrAccessUnchecked)
	}
	out := make([]PedestrianWay, len(p.Edges))
	for i, edge := range p.Edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		w, ok := batch.Ways[edge.WayID]
		if !ok {
			out[i] = PedestrianWay{WayID: edge.WayID}
			continue
		}
		if w.ID != edge.WayID {
			return nil, fmt.Errorf("%w: wrong pedestrian way", ErrAccessUnchecked)
		}
		out[i] = pedestrianAccess(w)
	}
	return out, nil
}

// RD-103. Vehicle permissions are irrelevant on foot. Only an explicit
// pedestrian permission can lift access=no, never private or another
// restriction. Unknown qualifiers cannot be resolved from this trace.
func pedestrianAccess(w osmpbf.Way) PedestrianWay {
	way := PedestrianWay{WayID: w.ID}
	if w.ID <= 0 || strings.TrimSpace(w.Tags["highway"]) == "" {
		return way
	}
	way.PlainSurfaceTag = plainSurfaceTag(w.Tags)
	foot, hasFoot := w.Tags["foot"]
	access, hasAccess := w.Tags["access"]
	explicit := hasFoot && openPedestrianValue(foot)
	way.PedestriansBarred = hasFoot && !explicit
	exception := access == "no" && explicit
	way.AccessRestricted = hasAccess && !openPedestrianValue(access) && !exception
	for key := range w.Tags {
		if key == "foot" || key == "access" {
			continue
		}
		// This includes conditional, directional, negated and one-way
		// forms in either key order. A malformed spelling cannot grant access.
		if osmpbf.PedestrianTag(key) {
			return way
		}
	}
	way.Checked = true
	return way
}

var singleSurface = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// No inference from the highway class, an adjoining way, a subfeature
// or a qualifier. Legacy loads lack the plain key and remain unknown.
func plainSurfaceTag(tags map[string]string) string {
	value := tags["surface"]
	if !singleSurface.MatchString(value) {
		return ""
	}
	for k := range tags {
		if k != "surface" && osmpbf.WalkingSurfaceTag(k) {
			return ""
		}
	}
	return value
}

// Reuse the project's explicit permission vocabulary (RD-063), without
// importing the car-specific key precedence.
func openPedestrianValue(value string) bool {
	switch value {
	case "yes", "designated", "permissive", "public", "allowed":
		return true
	}
	return false
}
