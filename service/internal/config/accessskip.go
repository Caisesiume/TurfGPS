package config

import (
	"fmt"
	"strconv"
	"strings"
)

// The mass-skip guard's margin (the Owner's decision on PR #306,
// https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7490451704,
// ADR-0009): how many more features, areas and ways together, a load of the
// access markings may skip than its predecessor did and still go current. The
// predecessor is the current load, or, where none is, the load most recently
// made current (FR-145, DECISIONS.md § RD-097). A load that skips more is not
// made current: a current load keeps serving, and where none was, none is.
//
// IT HAS NO DEFAULT, AND NONE MAY BE ADDED. No document gives its value, so a
// figure compiled in here would be an unexplained literal on a safety path
// (`CalculationSpecification.md § Conventions`). While it is unset, no load
// goes current once any load has been made current: only the first load ever,
// into a load table holding no row, goes current. It is read by the loader
// alone (`turfgps load-access-markings`), never by the service.
//
// ITS STRICT DIRECTION IS DOWNWARD. A skipped area is read as no area, so a
// leg through it is not refused by the area (ADR-0009); a larger margin lets a
// load that skipped more go current, and zero lets none go current that
// skipped more than its predecessor. Which value is safe is the Owner's to
// set; what this block holds is that a value arrives with the origin that
// justifies it.
const (
	EnvAccessSkipMargin       = "TURFGPS_ACCESS_SKIP_MARGIN"
	EnvAccessSkipMarginOrigin = "TURFGPS_ACCESS_SKIP_MARGIN_ORIGIN"
)

// AccessSkipMargin is the mass-skip guard's margin and where it comes from.
type AccessSkipMargin struct {
	// Count is the most features a load may skip beyond its predecessor's
	// count: zero or more.
	Count int64

	// Origin is where the value comes from — the measurement, or the record
	// that set it — as the deployment states it.
	Origin string
}

// LoadAccessSkipMargin reads the mass-skip guard's margin.
//
// It returns (nil, nil) when neither variable is set: no load goes current
// once any load has been made current. A margin without its origin, or an origin without a margin, is
// refused as a partial configuration, and so is a margin that is not a whole
// number at or above zero. A refusal stops the loader before it reads the
// file, so nothing is loaded.
func LoadAccessSkipMargin(lookup LookupFunc) (*AccessSkipMargin, error) {
	raw, haveValue := lookup(EnvAccessSkipMargin)
	origin, haveOrigin := lookup(EnvAccessSkipMarginOrigin)

	raw, origin = strings.TrimSpace(raw), strings.TrimSpace(origin)
	haveValue, haveOrigin = haveValue && raw != "", haveOrigin && origin != ""

	switch {
	case !haveValue && !haveOrigin:
		return nil, nil
	case !haveValue:
		return nil, fmt.Errorf("the skip margin is partially configured: %s is set and %s is not — the origin names a value, so set both, or neither to let no load replace the current one",
			EnvAccessSkipMarginOrigin, EnvAccessSkipMargin)
	case !haveOrigin:
		return nil, fmt.Errorf("%s is set without %s: a constant on a safety path is taken with its documented origin, never without one",
			EnvAccessSkipMargin, EnvAccessSkipMarginOrigin)
	}

	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return nil, fmt.Errorf("%s is %q, want a whole number of features at or above zero", EnvAccessSkipMargin, raw)
	}

	return &AccessSkipMargin{Count: n, Origin: origin}, nil
}
