package planner

import (
	"errors"
	"strings"
)

// AccessEstimate pairs a priced direct or park-and-walk stop with its
// deployment's confidence label (FR-081). The zero value is incomplete.
type AccessEstimate struct {
	stop       Stop
	confidence string
}

// NewAccessEstimate records a nonblank label verbatim. The deployment
// defines its meaning. Classification checks the candidate and position.
func NewAccessEstimate(stop Stop, confidence string) (AccessEstimate, error) {
	if stop.Time <= 0 {
		return AccessEstimate{}, ErrUnpricedStop
	}
	if strings.TrimSpace(confidence) == "" {
		return AccessEstimate{}, errors.New("access estimate requires a confidence level")
	}
	return AccessEstimate{stop: stop, confidence: confidence}, nil
}

// Stop returns a copy of the priced stop.
func (e AccessEstimate) Stop() Stop { return e.stop }

// Confidence returns the deployment's label without interpreting it.
func (e AccessEstimate) Confidence() string { return e.confidence }

func (e AccessEstimate) valid() bool {
	return e.stop.Time > 0 && strings.TrimSpace(e.confidence) != ""
}
