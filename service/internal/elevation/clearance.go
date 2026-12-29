package elevation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	maxClearanceBytes = 4 << 20
	maxClearances     = 1024
	maxDirectionSteps = 4096
)

// OpenClearance reads a pinned operator-reviewed publication. See
// docs/guides/clearance.md for the format and the operator's trust boundary.
func OpenClearance(path, digest string, load planner.AccessLoad, grades *Survey) (*Terrain, error) {
	if load.ID <= 0 || !surveySHA.MatchString(load.SHA256) || !surveySHA.MatchString(digest) {
		return nil, errors.New("invalid clearance or map identity")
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
	r := clearanceReader{rest: string(data), materials: make(map[planner.WalkSpan]string)}
	header := r.row()
	if len(header) != 3 || header[0] != "terrain-clearance-v1" || header[1] != strconv.FormatInt(load.ID, 10) || header[2] != load.SHA256 {
		return nil, errors.New("invalid clearance header or different map publication")
	}
	var records []Clearance
	targets := make(map[int32]planner.Point)
	restrictions := make(map[planner.StopFeature]planner.StopRestriction)
	for r.rest != "" {
		if len(records) >= maxClearances {
			return nil, errors.New("too many clearance records")
		}
		c, ok := clearanceSite(r.row(), load)
		if !ok {
			return nil, fmt.Errorf("invalid clearance site at line %d", r.line)
		}
		if prior, seen := targets[c.Site.ZoneID]; seen && prior != c.Site.Target {
			return nil, fmt.Errorf("conflicting zone target at line %d", r.line)
		}
		targets[c.Site.ZoneID] = c.Site.Target
		feature := c.Site.Stop.Feature
		restriction := feature.Restriction
		feature.Restriction = 0
		if prior, seen := restrictions[feature]; seen && prior != restriction {
			return nil, fmt.Errorf("conflicting feature restriction at line %d", r.line)
		}
		restrictions[feature] = restriction
		if !r.direction("out", &c.Outbound) || !r.direction("back", &c.Return) {
			return nil, fmt.Errorf("invalid clearance direction or stretch at line %d", r.line)
		}
		records = append(records, c)
	}
	if len(records) == 0 {
		return nil, errors.New("empty clearance publication")
	}
	return NewTerrain(load, grades, records)
}

type clearanceReader struct {
	rest      string
	line      int
	materials map[planner.WalkSpan]string
}

func (r *clearanceReader) row() []string {
	r.line++
	var line string
	line, r.rest, _ = strings.Cut(r.rest, "\n")
	if len(line) > 1024 {
		return nil
	}
	return strings.Split(line, "\t")
}

func clearanceID(s string, bits int) int64 {
	n, err := strconv.ParseInt(s, 10, bits)
	if err != nil || n <= 0 || strconv.FormatInt(n, 10) != s {
		return 0
	}
	return n
}

func clearancePoint(lat, lon string) (planner.Point, bool) {
	x, e1 := strconv.ParseFloat(lat, 64)
	y, e2 := strconv.ParseFloat(lon, 64)
	p := planner.Point{Latitude: x, Longitude: y}
	return p, e1 == nil && e2 == nil && validVertex(p) && lat != "-0" && lon != "-0" &&
		strconv.FormatFloat(x, 'f', -1, 64) == lat && strconv.FormatFloat(y, 'f', -1, 64) == lon
}

var clearanceKinds = map[string]planner.StopFeatureKind{
	"parking": planner.MappedParking, "lay-by": planner.MappedLayBy, "rest-area": planner.MappedRestArea,
	"service-road": planner.MappedServiceRoad, "permission": planner.MappedPermission,
}
var clearanceRestrictions = map[string]planner.StopRestriction{"unknown": 0, "none": planner.NoRestrictionRecorded, "recorded": planner.RestrictionRecorded}
var clearanceFlags = map[string]bool{"unknown": false, "yes": true}

func clearanceSite(f []string, load planner.AccessLoad) (Clearance, bool) {
	var c Clearance
	if len(f) != 12 || f[0] != "site" {
		return c, false
	}
	s := &c.Site
	s.Load = load
	s.ZoneID = int32(clearanceID(f[1], 32))
	target, ok := clearancePoint(f[2], f[3])
	if !ok {
		return c, false
	}
	s.Target = target
	s.Stop.DrivingWayID = clearanceID(f[4], 64)
	s.Stop.At, ok = clearancePoint(f[5], f[6])
	if !ok {
		return c, false
	}
	feature := &s.Stop.Feature
	feature.Kind = clearanceKinds[f[7]]
	feature.OSMType = f[8]
	feature.OSMID = clearanceID(f[9], 64)
	feature.Restriction, ok = clearanceRestrictions[f[10]]
	if !ok || feature.Kind == 0 || feature.OSMID == 0 || (f[8] != "n" && f[8] != "w" && f[8] != "r") {
		return c, false
	}
	if feature.Kind == planner.MappedServiceRoad && (feature.OSMType != "w" || feature.OSMID != s.Stop.DrivingWayID) {
		return c, false
	}
	// This key requires a checked candidate. Only the live map lookup
	// can establish site membership for the incoming position.
	feature.SiteChecked = feature.Kind == planner.MappedParking && feature.OSMType == "n"
	c.Drivable, ok = clearanceFlags[f[11]]
	return c, ok && s.ZoneID > 0 && s.Stop.DrivingWayID > 0
}

var clearanceStructures = map[string]planner.StructureResult{"unknown": 0, "clear": planner.StructuresClear, "separated": planner.LevelsSeparated}
var clearanceBarriers = map[string]planner.BarrierResult{"unknown": 0, "clear": planner.BarriersClear, "blocked": planner.BarrierBetween}
var clearanceMaterial = regexp.MustCompile("^[a-z][a-z0-9_-]{0,63}$")

func (r *clearanceReader) direction(label string, d *Direction) bool {
	f := r.row()
	if len(f) == 2 && f[0] == label && f[1] == "unknown" {
		return true
	}
	if len(f) != 7 || f[0] != label || !surveyToken.MatchString(f[1]) || f[1] == "unknown" {
		return false
	}
	d.Source = f[1]
	connected, cok := clearanceFlags[f[2]]
	areas, aok := clearanceFlags[f[3]]
	structures, sok := clearanceStructures[f[4]]
	barriers, bok := clearanceBarriers[f[5]]
	n := clearanceID(f[6], 32)
	if !cok || !aok || !sok || !bok || n == 0 || n > maxDirectionSteps {
		return false
	}
	d.Connected, d.AreasClear = connected, areas
	d.Structures, d.Barriers = structures, barriers
	for range n {
		step, ok := r.step()
		if !ok {
			return false
		}
		d.Steps = append(d.Steps, step)
	}
	return true
}

func (r *clearanceReader) step() (Step, bool) {
	var step Step
	f := r.row()
	if len(f) != 6 {
		return step, false
	}
	from, ok := clearancePoint(f[1], f[2])
	to, valid := clearancePoint(f[3], f[4])
	way := clearanceID(f[0], 64)
	if !ok || !valid || way == 0 {
		return step, false
	}
	step.Span = planner.WalkSpan{WayID: way, From: from, To: to}
	if f[5] == "unknown" {
		return step, true
	}
	if !clearanceMaterial.MatchString(f[5]) || f[5] == "mixed" {
		return step, false
	}
	// Check physical stretches across records without rewriting route identity.
	key := planner.WalkSpan{WayID: way, From: physicalKey(from), To: physicalKey(to)}
	if prior, seen := r.materials[key]; seen && prior != f[5] {
		return step, false
	}
	step.Surface = f[5]
	r.materials[key] = step.Surface
	key.From, key.To = key.To, key.From
	r.materials[key] = step.Surface
	return step, true
}
