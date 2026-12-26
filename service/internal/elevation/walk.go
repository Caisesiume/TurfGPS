package elevation

import (
	"context"
	"errors"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// ObservedWalk pins two independent publications. Site.Load identifies
// the checked road and footways. Manifest identifies the surface raster
// even on a path with no coverage.
type ObservedWalk struct {
	Site     planner.GroundSite
	Manifest string
	Spans    []ObservedSpan
}

// ObservedSpan relates raster observations to an actual routed stretch.
// Its samples describe the vertices only, never the intervening surface.
type ObservedSpan struct {
	Span       planner.WalkSpan
	Start, End Sample
}

// SameCell only reports a shared pixel when both visits had unique
// coverage. Two missing visits do not identify a common cell.
func (s ObservedSpan) SameCell() bool {
	return s.Start.Cell.Manifest != "" && s.Start.Cell == s.End.Cell
}

// ObserveWalk preserves visit order without bridging a gap, deducing
// ground elevation or converting a surface difference to a walking slope.
func (r *Reader) ObserveWalk(ctx context.Context, site planner.GroundSite, spans []planner.WalkSpan) (ObservedWalk, error) {
	var empty ObservedWalk
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if err := validateWalk(site, spans); err != nil {
		return empty, err
	}
	vertices := make([]planner.Point, len(spans)+1)
	vertices[0] = site.Stop.At
	for i, s := range spans {
		vertices[i+1] = s.To
	}
	samples, err := r.Read(ctx, vertices)
	if err != nil {
		return empty, err
	}
	out := ObservedWalk{Site: site, Manifest: r.manifest, Spans: make([]ObservedSpan, len(spans))}
	for i, s := range spans {
		out.Spans[i] = ObservedSpan{Span: s, Start: samples[i], End: samples[i+1]}
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	return out, nil
}

func validVertex(p planner.Point) bool {
	return p.Longitude >= -180 && p.Longitude <= 180 && p.Latitude >= -90 && p.Latitude <= 90
}

// physicalKey collapses aliases only for validation. Routed vertices
// and grade lookups must still match exactly as published.
func physicalKey(p planner.Point) planner.Point {
	if p.Latitude == 90 || p.Latitude == -90 {
		p.Longitude = 0
	} else if p.Longitude == -180 {
		p.Longitude = 180
	}
	return p
}

func validateWalk(site planner.GroundSite, spans []planner.WalkSpan) error {
	if site.Load.ID <= 0 || site.Load.SHA256 == "" || site.Stop.DrivingWayID <= 0 || site.ZoneID <= 0 ||
		len(spans) == 0 || physicalKey(site.Stop.At) == physicalKey(site.Target) || !validVertex(site.Stop.At) {
		return errors.New("missing site or walking path")
	}
	at := site.Stop.At
	for _, s := range spans {
		if s.WayID <= 0 || s.From != at || physicalKey(s.To) == physicalKey(s.From) || !validVertex(s.To) {
			return errors.New("unidentified or disconnected walking stretch")
		}
		at = s.To
	}
	if at != site.Target {
		return errors.New("walk does not reach target")
	}
	return nil
}
