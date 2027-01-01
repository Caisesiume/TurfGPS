package httpapi

import (
	"bytes"
	"context"
	"net/http"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	privateVisitsMedia = "application/vnd.turfgps.private-visits+json"
	privateReviewMedia = "application/vnd.turfgps.private-review+json"
)

func acceptsPrivateReview(h http.Header) bool {
	return acceptsReview(h) && explicitlyAccepts(h, privateVisitsMedia) && explicitlyAccepts(h, privateReviewMedia)
}

func (s RecommendationSession) allowsPrivateVisits(h http.Header, placed int) bool {
	return s.PrivateVisits && placed == 0 && explicitlyAccepts(h, routeMedia) && explicitlyAccepts(h, privateVisitsMedia)
}

type privateAccess struct {
	Warnings []privateWarning `json:"warnings"`
	Visits   []privateVisit   `json:"visits"`
}

type privateWarning struct {
	Leg    int           `json:"leg"`
	Marked []privateMark `json:"marked"`
}

type privateMark struct {
	Kind    string     `json:"kind"`
	OSMType string     `json:"osm_type"`
	OSMID   int64      `json:"osm_id,string"`
	From    int        `json:"from"`
	To      int        `json:"to"`
	At      *wirePoint `json:"at,omitempty"`
}

type privateVisit struct {
	Zone            int32   `json:"zone"`
	AdditionalZones []int32 `json:"additionalZones,omitempty"`
	Leg             int     `json:"leg"`
	Vertex          int     `json:"vertex"`
	Mark            *int    `json:"mark"`
}

// Match journey.ts feature order and merged spans. Keep original indices,
// including barriers and marks unrelated to any suggested stop.
func privateMarks(l planner.Leg) ([]privateMark, error) {
	if !l.Warned || len(l.Marked) == 0 {
		return nil, errWarning
	}
	type feature struct {
		kind string
		id   int64
	}
	ends := make(map[feature]int)
	marks := make([]privateMark, len(l.Marked))
	previous := 0
	for i, m := range l.Marked {
		f := feature{m.OSMType, m.OSMID}
		end, seen := ends[f]
		if m.OSMID <= 0 || m.From < previous || m.From >= m.To || m.To >= len(l.Shape) || (seen && m.From <= end) {
			return nil, errWarning
		}
		previous, ends[f] = m.From, m.To
		w := privateMark{Kind: m.Kind, OSMType: m.OSMType, OSMID: m.OSMID, From: m.From, To: m.To}
		switch {
		case m.Kind == "way" && m.OSMType == "w" && m.At == (planner.Point{}):
			j := m.From
			for j < m.To && l.Shape[j] == l.Shape[j+1] {
				j++
			}
			if j == m.To {
				return nil, errWarning
			}
		case m.Kind == "barrier" && m.OSMType == "n" && validMapPoint(m.At):
			at := wirePoint(m.At)
			w.At = &at
		default:
			return nil, errWarning
		}
		marks[i] = w
	}
	return marks, nil
}

func buildPrivateReport(ctx context.Context, offers []planner.PresentedAlternative, notice string, features mapFeatures) (map[string]any, error) {
	if len(offers) != 1 {
		return nil, errWarning
	}
	a := offers[0]
	visits, ok := a.PrivateVisits()
	if !ok {
		return nil, errWarning
	}
	access, err := encodePrivateAccess(a, visits)
	if err != nil {
		return nil, err
	}
	var plain bytes.Buffer
	if err := planner.WriteStopNotices(&plain)(ctx, offers, notice); err != nil {
		return nil, err
	}
	report, err := attachMaps(ctx, &plain, offers, 0, features, access)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errWarning
	}
	return report, nil
}

func encodePrivateAccess(a planner.PresentedAlternative, visits []planner.PrivateVisit) (*privateAccess, error) {
	if len(visits) != len(a.Stops) {
		return nil, errWarning
	}
	access := &privateAccess{Visits: make([]privateVisit, 0, len(visits))}
	for i, l := range a.Journey.Legs {
		if !l.Warned && len(l.Marked) == 0 {
			continue
		}
		marks, err := privateMarks(l)
		if err != nil {
			return nil, err
		}
		access.Warnings = append(access.Warnings, privateWarning{Leg: i, Marked: marks})
	}
	if len(access.Warnings) == 0 {
		return nil, errWarning
	}
	seen := make(map[int32]bool)
	hasReserve := false
	for i, v := range visits {
		if i > 0 {
			prev := visits[i-1]
			if v.Leg < prev.Leg || (v.Leg == prev.Leg && v.Vertex <= prev.Vertex) {
				return nil, errWarning
			}
		}
		s := a.Stops[i]
		if s.ReserveUpperBound != 0 {
			if hasReserve || s.ReserveUpperBound < 0 || len(s.ZoneIDs()) != 1 {
				return nil, errWarning
			}
			hasReserve = true
		}
		visit, err := encodePrivateVisit(a.Journey, v, s.At)
		if err != nil || !visit.bindZones(s.ZoneIDs(), seen) {
			return nil, errWarning
		}
		access.Visits = append(access.Visits, visit)
	}
	if hasReserve != (a.JourneyUpper != nil) {
		return nil, errWarning
	}
	return access, nil
}

func encodePrivateVisit(journey planner.Journey, v planner.PrivateVisit, at planner.Point) (privateVisit, error) {
	if v.Leg < 0 || v.Leg >= len(journey.Legs) {
		return privateVisit{}, errWarning
	}
	l := journey.Legs[v.Leg]
	if v.Vertex <= 0 || v.Vertex >= len(l.Shape)-1 || l.Shape[v.Vertex] != at {
		return privateVisit{}, errWarning
	}
	visit := privateVisit{Leg: v.Leg, Vertex: v.Vertex}
	// Only planner evidence can prove an unaffected stop. A gap between
	// marks on a warned leg is never such a proof.
	if l.Warned {
		if v.Mark < 0 || v.Mark >= len(l.Marked) {
			return privateVisit{}, errWarning
		}
		m := l.Marked[v.Mark]
		if m.Kind != "way" || v.Vertex <= m.From || v.Vertex >= m.To {
			return privateVisit{}, errWarning
		}
		visit.Mark = &v.Mark
	} else if v.Mark != -1 {
		return privateVisit{}, errWarning
	}
	return visit, nil
}

// Use the same ordered captures as planner.WriteStopNotices.
func (v *privateVisit) bindZones(ids []int32, seen map[int32]bool) bool {
	if len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return false
		}
		seen[id] = true
	}
	v.Zone, v.AdditionalZones = ids[0], ids[1:]
	return true
}
