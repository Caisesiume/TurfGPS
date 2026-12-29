package accessstore

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestRestrictedParkingRejectsInvalidInput(t *testing.T) {
	for _, at := range []planner.Point{{Latitude: math.NaN()}, {Latitude: -91}, {Longitude: 181}} {
		if got, _, err := (&Store{}).RestrictedParking(t.Context(), at); got || !errors.Is(err, ErrUnchecked) {
			t.Fatalf("invalid input returned %v, %v", got, err)
		}
	}
}

type parkingResult struct {
	value *bool
	err   error
}

func (r parkingResult) Scan(dest ...any) error {
	if r.err == nil {
		*dest[0].(*int64) = 1
		*dest[1].(*string) = "digest"
		*dest[2].(*bool) = true
		*dest[3].(*bool) = true
		*dest[5].(**bool) = r.value
	}
	return r.err
}

func TestRestrictedParkingResult(t *testing.T) {
	yes, no := true, false
	failure := errors.New("query failed")
	for _, tc := range []struct {
		row  parkingResult
		want bool
		err  error
	}{
		{parkingResult{value: &yes}, true, nil},
		{parkingResult{value: &no}, false, nil},
		{parkingResult{}, false, ErrUnchecked},
		{parkingResult{err: pgx.ErrNoRows}, false, ErrNoCurrentLoad},
		{parkingResult{err: failure}, false, failure},
	} {
		got, load, err := readRestrictedParking(tc.row)
		if err == nil && load != (planner.AccessLoad{ID: 1, SHA256: "digest"}) {
			t.Fatalf("load=%v", load)
		}
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Fatalf("got (%v,%v), want (%v,%v)", got, err, tc.want, tc.err)
		}
	}
}

func TestRestrictedParkingCountsOnce(t *testing.T) {
	if strings.Count(restrictedParkingQuery, extractQuery) != 1 || strings.Count(restrictedParkingQuery, "count(*)") != 6 || strings.Contains(noticePublicationQuery, "count(") {
		t.Fatal("expected one complete load validation and a count-free identity read")
	}
}
