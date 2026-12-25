package planner

import (
	"errors"
	"math/big"
	"regexp"
	"strings"
)

// The operator supplies the release's canonical CalculationSpecification.md
// alongside the deployment settings. Do not retain a second policy file.
func stoppingBound(spec string) string {
	const heading = "\n## The maximum speed limit for a stopping road\n"
	doc := "\n" + strings.ReplaceAll(spec, "\r\n", "\n")
	if strings.Count(doc, heading) != 1 {
		return ""
	}
	_, section, _ := strings.Cut(doc, heading)
	section, _, _ = strings.Cut(section, "\n## ")
	matches := regexp.MustCompile(`(?m)^The constant is \*\*([0-9.]+) km/h\*\*`).FindAllStringSubmatch(section, -1)
	if len(matches) != 1 {
		return ""
	}
	return matches[0][1]
}

// StoppingRoad reports the way at the identified feature. The map source
// establishes ClassAdmitted under SPECIFICATION.md § Enforceable exclusions
// and supplies the resolved highest applicable numeric limit in km/h.
// A missing decision or unestablished limit never admits the way.
type StoppingRoad struct {
	WayID               int64
	ClassAdmitted       bool
	EstablishedLimitKPH string
	// Manoeuvre is timing evidence only. It never grants access.
	Manoeuvre Manoeuvre
}

type StoppingRoadPolicy struct {
	maximum *big.Rat
	origin  string
}

func ParseStoppingRoadPolicy(value, origin, calculationSpecification string) (StoppingRoadPolicy, error) {
	limit := positiveDecimal(value)
	bound := positiveDecimal(stoppingBound(calculationSpecification))
	if limit == nil || bound == nil || limit.Cmp(bound) > 0 || strings.TrimSpace(origin) == "" {
		return StoppingRoadPolicy{}, errors.New("invalid stopping road maximum or missing origin")
	}
	return StoppingRoadPolicy{maximum: limit, origin: strings.TrimSpace(origin)}, nil
}

func (p StoppingRoadPolicy) admits(r StoppingRoad) bool {
	speed := positiveDecimal(r.EstablishedLimitKPH)
	return p.maximum != nil && r.WayID > 0 && r.ClassAdmitted && speed != nil && speed.Cmp(p.maximum) <= 0
}

// WithStoppingRoadPolicy binds the validated deployment setting to each road.
func WithStoppingRoadPolicy(policy StoppingRoadPolicy) Option {
	return func(p *Planner) error {
		if policy.maximum == nil || policy.origin == "" {
			return errors.New("unconfigured stopping road maximum")
		}
		p.stopping = policy
		return nil
	}
}
