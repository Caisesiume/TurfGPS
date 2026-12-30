package elevation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Stops freezes independent reviews for one map publication. Only Excluded
// runs before correlation. Neither pricing nor ground accepts an unset way.
type Stops struct {
	snapshot     string
	measurements map[int32]planner.CoordinateMeasurement
	reviews      map[planner.GroundSite]planner.CoordinateReview
	load         planner.AccessLoad
	allowed      map[planner.GroundSite]bool
	timing       map[planner.StoppingPosition]planner.Manoeuvre
	ground       map[planner.GroundSite]planner.GroundEvidence
}

// OpenStops verifies the entire operator publication before exposing any
// decisions. See docs/guides/stops.md for the evidence behind each field.
func OpenStops(path, digest string, load planner.AccessLoad) (*Stops, error) {
	if load.ID <= 0 || !surveySHA.MatchString(load.SHA256) || !surveySHA.MatchString(digest) {
		return nil, errors.New("invalid stop review or map identity")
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
	r := clearanceReader{rest: string(data)}
	h := r.row()
	if len(h) != 3 || (h[0] != "stops-v1" && h[0] != "stops-v2" && h[0] != "stops-v3") || h[1] != strconv.FormatInt(load.ID, 10) || h[2] != load.SHA256 {
		return nil, errors.New("invalid stop header or different map publication")
	}
	s := &Stops{
		snapshot:     digest,
		measurements: make(map[int32]planner.CoordinateMeasurement),
		reviews:      make(map[planner.GroundSite]planner.CoordinateReview),
		load:         load,
		allowed:      make(map[planner.GroundSite]bool),
		timing:       make(map[planner.StoppingPosition]planner.Manoeuvre),
		ground:       make(map[planner.GroundSite]planner.GroundEvidence),
	}
	targets := make(map[int32]planner.Point)
	seen := make(map[planner.GroundSite]bool)
	surfaces := newStopSurfaces()
	for r.rest != "" {
		f := r.row()
		site, ok := stopSite(f, load, h[0] != "stops-v1")
		if !ok || len(seen) >= maxClearances {
			return nil, fmt.Errorf("invalid or excess stop at line %d", r.line)
		}
		if t, known := targets[site.ZoneID]; known && t != site.Target {
			return nil, fmt.Errorf("conflicting zone target at line %d", r.line)
		}
		targets[site.ZoneID] = site.Target
		if site.Stop.Feature.Kind == planner.MappedParking {
			id := site.Stop.Feature.OSMID
			if prior, known := surfaces.nodes[id]; known && prior != site.Stop.At {
				return nil, fmt.Errorf("conflicting parking node at line %d", r.line)
			}
			surfaces.nodes[id] = site.Stop.At
		}
		key := site
		key.Stop.At = physicalKey(key.Stop.At)
		if seen[key] {
			return nil, fmt.Errorf("duplicate stop at line %d", r.line)
		}
		seen[key] = true
		switch f[6] {
		case "exclude":
			if f[7] != "-" {
				return nil, fmt.Errorf("manoeuvre on excluded stop at line %d", r.line)
			}
			continue
		case "service-walk", "parking-walk": // No direct finding, even within direct range.
		case "service-direct", "parking-direct":
			evidence, ok := surfaces.read(&r, site, f[8])
			if !ok {
				return nil, fmt.Errorf("invalid direct evidence at line %d", r.line)
			}
			s.ground[site] = evidence
		default:
			return nil, fmt.Errorf("invalid stop decision at line %d", r.line)
		}
		var m planner.Manoeuvre
		switch f[7] {
		case "roadside":
			m = planner.Roadside
		case "parking-or-rest":
			m = planner.ParkingOrRest
		case "intersection":
			m = planner.ViaIntersection
		default:
			return nil, fmt.Errorf("invalid manoeuvre for zone %d", site.ZoneID)
		}
		if prev, known := s.timing[site.Stop]; known && prev != m {
			return nil, fmt.Errorf("conflicting manoeuvre for zone %d", site.ZoneID)
		}
		s.allowed[site] = true
		s.timing[site.Stop] = m
		if h[0] == "stops-v3" && !s.readCoordinates(&r, site) {
			return nil, fmt.Errorf("invalid coordinate evidence at line %d", r.line)
		}
	}
	if len(seen) == 0 {
		return nil, errors.New("empty stop publication")
	}
	return s, nil
}

func stopSite(f []string, load planner.AccessLoad, allowParking bool) (planner.GroundSite, bool) {
	parking := allowParking && len(f) == 10
	if (!parking && len(f) != 9) || !surveyToken.MatchString(f[8]) {
		return planner.GroundSite{}, false
	}
	site := planner.GroundSite{Load: load, ZoneID: int32(clearanceID(f[0], 32))}
	way := clearanceID(f[3], 64)
	site.Stop.DrivingWayID = way
	if parking {
		node := clearanceID(f[9], 64)
		if node == 0 || (f[6] != "parking-walk" && f[6] != "parking-direct" && f[6] != "exclude") {
			return planner.GroundSite{}, false
		}
		site.Stop.Feature = planner.StopFeature{Kind: planner.MappedParking, OSMType: "n", OSMID: node, Restriction: planner.NoRestrictionRecorded, SiteChecked: true}
	} else {
		if f[6] != "service-walk" && f[6] != "service-direct" && f[6] != "exclude" {
			return planner.GroundSite{}, false
		}
		site.Stop.Feature = planner.StopFeature{Kind: planner.MappedServiceRoad, OSMType: "w", OSMID: way, Restriction: planner.NoRestrictionRecorded}
	}
	var targetOK, stopOK bool
	site.Target, targetOK = clearancePoint(f[1], f[2])
	site.Stop.At, stopOK = clearancePoint(f[4], f[5])
	return site, site.ZoneID > 0 && way > 0 && targetOK && stopOK
}

// Excluded checks the full site twice. Before correlation the service
// feature itself identifies the only possible way. Never replace a
// different resolved way with the reviewed one.
func (s *Stops) Excluded(ctx context.Context, z corridor.Zone, pos planner.StoppingPosition) (bool, error) {
	if err := ctx.Err(); err != nil {
		return true, err
	}
	if s == nil || s.allowed == nil {
		return true, errors.New("stop reviews unavailable")
	}
	if pos.DrivingWayID == 0 && pos.Feature.Kind == planner.MappedServiceRoad {
		pos.DrivingWayID = pos.Feature.OSMID
	}
	site := planner.GroundSite{Load: s.load, Stop: pos, ZoneID: z.ID, Target: planner.Point{Latitude: z.Latitude, Longitude: z.Longitude}}
	return !s.allowed[site], nil
}

// Manoeuvre supplies timing only after the zone-specific exclusion check.
func (s *Stops) Manoeuvre(ctx context.Context, pos planner.StoppingPosition) (planner.Manoeuvre, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if s == nil || s.timing[pos] == 0 {
		return 0, errors.New("no reviewed manoeuvre for resolved stop")
	}
	return s.timing[pos], nil
}

// CheckGround withholds inconclusive evidence. The planner still checks
// the complete link, road tags and publication on the actual journey.
func (s *Stops) CheckGround(ctx context.Context, site planner.GroundSite) (planner.GroundEvidence, error) {
	if err := ctx.Err(); err != nil {
		return planner.GroundEvidence{}, err
	}
	if s == nil || s.ground == nil || site.Load != s.load {
		return planner.GroundEvidence{}, errors.New("stop reviews unavailable for map publication")
	}
	g := s.ground[site]
	if g.Geometry != nil {
		g.Geometry = copyStopGeometry(g.Geometry)
	}
	return g, nil
}
