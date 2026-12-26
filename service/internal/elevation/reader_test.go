package elevation

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestElevationInputs(t *testing.T) {
	t.Parallel()
	pool := new(pgxpool.Pool) // invalid requests must never query
	digest := strings.Repeat("ab", 32)
	for _, bad := range []string{"", digest[:63], strings.ToUpper(digest), strings.Repeat("z", 64)} {
		if _, err := New(pool, bad); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := New(nil, digest); err == nil {
		t.Fatal("nil pool")
	}
	reader, err := New(pool, digest)
	if err != nil {
		t.Fatal(err)
	}
	for _, points := range [][]planner.Point{nil, {{}, {Latitude: math.NaN()}}, {{Longitude: math.Inf(1)}}, {{Latitude: -91}}, {{Longitude: 181}}} {
		if got, err := reader.Read(t.Context(), points); err == nil || got != nil {
			t.Fatal(got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := reader.Read(ctx, []planner.Point{{}}); !errors.Is(err, context.Canceled) || got != nil {
		t.Fatal(got, err)
	}
}
