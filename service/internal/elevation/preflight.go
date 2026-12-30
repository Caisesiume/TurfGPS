package elevation

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// ReviewPin and ReviewFiles are optional offline inputs. A supplied file
// must validate even if another layer is absent.
type ReviewPin struct{ Path, SHA256 string }
type ReviewFiles struct{ Stops, Survey, Clearance, Obstacles ReviewPin }

// CoverageReport describes evidence only. It never grants access.
type CoverageReport struct {
	Mode     string
	Site     planner.GroundSite
	Spans    []planner.WalkSpan
	Findings []string
}

func readPlan(load planner.AccessLoad, plan string) (CoverageReport, error) {
	var p CoverageReport
	r := clearanceReader{rest: strings.ReplaceAll(plan, "\r\n", "\n")}
	h := r.row()
	if len(plan) > maxClearanceBytes || len(h) != 3 || (h[0] != "direct" && h[0] != "walk") || clearanceID(h[1], 64) != load.ID || h[2] != load.SHA256 {
		return p, errors.New("invalid plan or different map publication")
	}
	// The plan identifies a site. It cannot assert drivability or surface.
	c, ok := clearanceSite(append(r.row(), "unknown"), load)
	if !ok {
		return p, errors.New("invalid plan site")
	}
	p.Mode, p.Site = h[0], c.Site
	p.Findings = []string{}
	for r.rest != "" {
		f := r.row()
		if p.Mode != "walk" || len(f) != 5 || len(p.Spans) >= maxDirectionSteps {
			return p, fmt.Errorf("unexpected plan row %d", r.line)
		}
		from, a := clearancePoint(f[1], f[2])
		to, b := clearancePoint(f[3], f[4])
		way := clearanceID(f[0], 64)
		if !a || !b || way == 0 {
			return p, fmt.Errorf("invalid plan span at line %d", r.line)
		}
		p.Spans = append(p.Spans, planner.WalkSpan{WayID: way, From: from, To: to})
	}
	return p, nil
}

// Preflight uses the live readers and exact vector predicate independently
// so a missing base review cannot mask a vector finding or vice versa.
func Preflight(ctx context.Context, load planner.AccessLoad, plan string, files ReviewFiles) (CoverageReport, error) {
	p, err := readPlan(load, plan)
	if err != nil {
		return CoverageReport{}, err
	}
	var grades *Survey
	if f := files.Survey; f != (ReviewPin{}) {
		grades, err = OpenSurvey(f.Path, f.SHA256, load)
		if err != nil {
			return CoverageReport{}, fmt.Errorf("survey: %w", err)
		}
	}
	var terrain *Terrain
	if f := files.Clearance; f != (ReviewPin{}) {
		terrain, err = OpenClearance(f.Path, f.SHA256, load, grades)
	} else {
		terrain, err = NewTerrain(load, grades, nil)
	}
	if err != nil {
		return CoverageReport{}, fmt.Errorf("terrain: %w", err)
	}
	var vectors *Obstacles
	if f := files.Obstacles; f != (ReviewPin{}) {
		vectors, err = OpenObstacles(f.Path, f.SHA256, load)
		if err != nil {
			return CoverageReport{}, fmt.Errorf("obstacles: %w", err)
		}
	}
	var ground planner.GroundEvidence
	if f := files.Stops; f != (ReviewPin{}) {
		stops, err := OpenStops(f.Path, f.SHA256, load)
		if err != nil {
			return CoverageReport{}, fmt.Errorf("stops: %w", err)
		}
		ground, err = stops.CheckGround(ctx, p.Site)
		if err != nil {
			return CoverageReport{}, err
		}
		if !stops.allowed[p.Site] {
			p.add("stop: absent or excluded")
		}
	}
	if p.Mode == "direct" {
		if ground.Site != p.Site || !ground.CompleteProfile || !ground.CompatibleTerrain {
			p.add("direct: missing compatible ground profile")
		}
		p.vector("direct", vectors, planner.WalkSpan{From: p.Site.Stop.At, To: p.Site.Target}, ground.Barriers)
	} else {
		walk, err := terrain.CheckWalkTerrain(ctx, p.Site, p.Spans)
		if err != nil {
			return CoverageReport{}, err
		}
		c := terrain.find(p.Site, p.Spans)
		if c == nil {
			p.add("clearance: no exact path")
		} else {
			if !c.Drivable {
				p.add("clearance: unknown drivability")
			}
			p.direction("out", c.Outbound)
			p.direction("back", c.Return)
		}
		for i, s := range walk.Samples {
			label := fmt.Sprintf("span %d", i+1)
			if s.Ground == nil {
				p.add(label + ": missing grade")
			} else if i > 0 {
				prev := walk.Samples[i-1].Ground
				if prev != nil && *prev.EndMetres != *s.Ground.StartMetres {
					p.add(label + ": discontinuous grade")
				}
			}
			p.vector(label, vectors, s.Span, walk.Barriers)
		}
		if !walk.CompleteProfile && len(p.Findings) == 0 {
			p.add("walk: incomplete terrain profile")
		}
	}
	return p, ctx.Err()
}

func (p *CoverageReport) add(s string) { p.Findings = append(p.Findings, s) }

func (p *CoverageReport) direction(name string, d Direction) {
	if d.empty() {
		p.add(name + ": missing direction")
		return
	}
	if !d.Connected {
		p.add(name + ": unknown connection")
	}
	if !d.AreasClear {
		p.add(name + ": unknown area clearance")
	}
	if d.Structures == planner.LevelsSeparated {
		p.add(name + ": separated levels")
	} else if d.Structures != planner.StructuresClear {
		p.add(name + ": unknown structures")
	}
	if d.Barriers == planner.BarrierBetween {
		p.add(name + ": blocked")
	} else if d.Barriers != planner.BarriersClear {
		p.add(name + ": unknown barriers")
	}
	for i, s := range d.Steps {
		if strings.TrimSpace(s.Surface) == "" {
			p.add(fmt.Sprintf("%s step %d: missing surface", name, i+1))
		}
	}
}

func (p *CoverageReport) vector(label string, o *Obstacles, s planner.WalkSpan, base planner.BarrierResult) {
	if o == nil {
		p.add(label + ": obstacle unavailable")
		return
	}
	switch o.check(s) {
	case planner.BarrierBetween:
		if s.From == s.To {
			p.add(label + ": coincident obstacle conflict")
		} else if base == planner.BarriersClear {
			p.add(label + ": obstacle contradicts clear review")
		} else {
			p.add(label + ": obstacle blocked")
		}
	case planner.BarriersClear:
	default:
		p.add(label + ": obstacle unresolved")
	}
}
