package planner

import (
	"context"
	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"math"
	"math/big"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestDirectTolerancePolicyMatchesSpecification(t *testing.T) {
	t.Parallel()

	doc, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(doc), "## Direct-access tolerance")
	section, _, _ = strings.Cut(section, "\n## ")
	bounds := regexp.MustCompile(`coordinate lies within \*\*([0-9]+(?:\.[0-9]+)?) metres\*\*`).FindAllStringSubmatch(section, -1)
	if !found || len(bounds) != 1 || bounds[0][1] != strings.TrimSpace(directMaximumText) {
		t.Fatal("regenerate directtolerance.max from CalculationSpecification.md § Direct-access tolerance")
	}
}

func testDirectTolerance(t *testing.T) DirectTolerance {
	t.Helper()

	maximum := strings.TrimSpace(directMaximumText)
	limit := positiveDecimal(maximum)
	if limit == nil {
		t.Fatal("invalid direct-access maximum")
	}
	half := new(big.Rat).Quo(limit, big.NewRat(2, 1))
	d, err := ParseDirectTolerance(half.FloatString(len(maximum)+1), "test deployment")
	if err != nil || !d.valid() || d.metres <= 0 || d.metres >= queryMetres(limit) {
		t.Fatalf("expected a tighter direct tolerance, got %v, %v", d, err)
	}
	return d
}

func TestDirectToleranceConfiguration(t *testing.T) {
	t.Parallel()

	maximum := strings.TrimSpace(directMaximumText)
	atMax, err := ParseDirectTolerance(maximum, " decision ")
	if err != nil || !atMax.valid() || atMax.origin != "decision" {
		t.Fatalf("documented maximum: %v, %v", atMax, err)
	}
	tighter := testDirectTolerance(t)
	stop := Point{}
	zone := northBy(tighter.metres * 1.5)(stop)
	if !atMax.within(stop, zone) || tighter.within(stop, zone) {
		t.Fatal("tightening the configured tolerance should exclude this zone from direct access")
	}

	// A decimal increment too small to survive conversion to float64.
	above := maximum
	if !strings.Contains(above, ".") {
		above += "."
	}
	above += strings.Repeat("0", 30) + "1"
	for _, value := range []string{above, "", "-1", "NaN", "Inf", "1/2", "1e-1", "0x1", "0,1"} {
		if d, err := ParseDirectTolerance(value, "decision"); err == nil || d.valid() {
			t.Errorf("accepted %q", value)
		}
	}
	for _, origin := range []string{"", " \t"} {
		if d, err := ParseDirectTolerance(maximum, origin); err == nil || d.valid() {
			t.Errorf("accepted origin %q", origin)
		}
	}
}

func TestDirectToleranceBoundary(t *testing.T) {
	t.Parallel()

	stop := Point{Latitude: 58, Longitude: 15}
	zone := northBy(testDirectTolerance(t).metres)(stop)
	// Express the measured float exactly, then tighten by less than one ULP.
	distance := new(big.Rat).SetFloat64(endDistance(stop, zone))
	places := distance.Denom().BitLen() + 20
	step := new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Lsh(big.NewInt(1), uint(places)))
	for _, delta := range []*big.Rat{step, new(big.Rat), new(big.Rat).Neg(step)} {
		value := new(big.Rat).Add(distance, delta).FloatString(places)
		d, err := ParseDirectTolerance(value, "boundary test")
		if err != nil {
			t.Fatal(err)
		}
		if d.within(stop, zone) != (delta.Sign() >= 0) {
			t.Errorf("wrong direct access decision at distance + %v m", delta)
		}
	}
}

func TestDirectToleranceZeroAndInvalidPoints(t *testing.T) {
	t.Parallel()

	var unset DirectTolerance
	if unset.valid() || unset.within(Point{}, Point{}) {
		t.Fatal("unconfigured tolerance allowed direct access")
	}
	zero, err := ParseDirectTolerance("0", "coincident only")
	if err != nil || !zero.valid() || !zero.within(Point{}, Point{}) || zero.within(Point{}, Point{Longitude: 1}) {
		t.Fatalf("explicit zero tolerance: %v, %v", zero, err)
	}

	d := testDirectTolerance(t)
	// Each invalid coordinate sits beside a valid one, so omitting either
	// point check would admit an out-of-range stop or zone.
	for _, pair := range [][2]Point{
		{{Latitude: 90}, {Latitude: math.Nextafter(90, 91)}},
		{{Latitude: -90}, {Latitude: math.Nextafter(-90, -91)}},
		{{Longitude: 180}, {Longitude: math.Nextafter(180, 181)}},
		{{Longitude: -180}, {Longitude: math.Nextafter(-180, -181)}},
		{{}, {Latitude: math.NaN()}}, {{}, {Longitude: math.NaN()}},
		{{}, {Latitude: math.Inf(1)}}, {{}, {Longitude: math.Inf(-1)}},
	} {
		a, b := pair[0], pair[1]
		if !d.within(a, a) || d.within(a, b) || d.within(b, a) {
			t.Errorf("expected only %v to be valid alongside %v", a, b)
		}
	}
}

func TestPromotionEnforcesConfiguredDirectTolerance(t *testing.T) {
	t.Parallel()
	tight := testDirectTolerance(t)
	max, err := ParseDirectTolerance(strings.TrimSpace(directMaximumText), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	target := northBy(tight.metres * 1.5)(shops)
	zones := []corridor.Zone{{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}}
	for _, tc := range []struct {
		policy DirectTolerance
		want   AccessClass
	}{{max, AccessDirectRoad}, {tight, AccessParkAndWalk}, {DirectTolerance{}, AccessUncertain}} {
		p, req := promotionFixture(t, zones, nil, nil)
		setTestCap(t, p, len(zones))
		p.stopping = testRoadPolicy(t)
		if tc.policy.valid() {
			if err := WithDirectTolerance(tc.policy)(p); err != nil {
				t.Fatal(err)
			}
		}
		batch, err := p.Promote(t.Context(), req, nil)
		if err != nil {
			t.Fatal(err)
		}
		checks := fixtureChecks(t, map[int32]AccessClass{7: tc.want})
		checks.Identify = func(context.Context, corridor.Zone) (StopFeature, *Point, error) {
			at := shops
			return StopFeature{Kind: MappedParking, OSMType: "n", OSMID: 42, Restriction: NoRestrictionRecorded}, &at, nil
		}
		got, err := batch[0].ClassifyAccess(t.Context(), checks)
		if !tc.policy.valid() {
			if got != nil || err == nil {
				t.Fatal("classified without deployment policy")
			}
			continue
		}
		if err != nil || len(got) != 1 || got[0].Class() != tc.want {
			t.Fatalf("expected %v, got %+v %v", tc.want, got, err)
		}
	}
}
