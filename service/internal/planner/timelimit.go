package planner

import (
	"errors"
	"regexp"
	"strings"
)

// TimeLimit retains the exact seconds entered by the user. Its zero value
// means no limit was entered.
type TimeLimit struct {
	seconds string
}

var plainDecimal = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]+)?$`)

// ParseTimeLimit accepts positive JSON numbers written without an exponent.
func ParseTimeLimit(seconds string) (TimeLimit, error) {
	limit := TimeLimit{seconds: seconds}
	if !limit.Valid() {
		return TimeLimit{}, errors.New("expected a positive decimal number of seconds")
	}

	return limit, nil
}

// Valid reports whether the limit is a positive plain decimal.
func (l TimeLimit) Valid() bool {
	return plainDecimal.MatchString(l.seconds) && strings.ContainsAny(l.seconds, "123456789")
}
