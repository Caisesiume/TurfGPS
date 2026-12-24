package config

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	EnvPromotionCap       = "TURFGPS_PROMOTION_CAP"
	EnvPromotionCapOrigin = "TURFGPS_PROMOTION_CAP_ORIGIN"
)

// PromotionCap is the deployment's bound from CalculationSpecification.md
// § Bounding the candidate set and the record supporting it.
type PromotionCap struct {
	Count  int
	Origin string
}

// LoadPromotionCap leaves promotion unavailable when both settings are absent.
func LoadPromotionCap(lookup LookupFunc) (*PromotionCap, error) {
	raw, hasCount := lookup(EnvPromotionCap)
	origin, hasOrigin := lookup(EnvPromotionCapOrigin)
	if !hasCount && !hasOrigin {
		return nil, nil
	}
	raw = strings.TrimSpace(raw)
	origin = strings.TrimSpace(origin)
	count, err := strconv.Atoi(raw)
	if err != nil || count <= 0 || strings.HasPrefix(raw, "+") || origin == "" {
		return nil, fmt.Errorf("%s requires a positive decimal integer and %s requires its documented origin", EnvPromotionCap, EnvPromotionCapOrigin)
	}
	return &PromotionCap{Count: count, Origin: origin}, nil
}
