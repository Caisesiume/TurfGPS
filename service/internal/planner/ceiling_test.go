package planner

import (
	"math/big"
	"strings"
	"testing"
)

func TestCeilingMultiplierKeepsExactDeploymentValue(t *testing.T) {
	t.Parallel()

	maximum, ok := new(big.Rat).SetString(MaxCeilingMultiplier)
	if !ok {
		t.Fatal("invalid ceiling multiplier maximum")
	}
	// The difference is too small to survive a round trip through float64.
	precision := len(MaxCeilingMultiplier) + 20
	step := new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(precision)), nil))
	lower := new(big.Rat).Sub(maximum, step)
	above := new(big.Rat).Add(maximum, step)

	const origin = "test deployment decision"
	for _, want := range []*big.Rat{maximum, lower, step} {
		m, err := ParseCeilingMultiplier(want.FloatString(precision), " "+origin+" ")
		if err != nil {
			t.Fatal(err)
		}
		var p Planner
		if err := WithCeilingMultiplier(m)(&p); err != nil {
			t.Fatal(err)
		}
		if p.ceiling.factor == nil || p.ceiling.factor.Cmp(want) != 0 || p.ceiling.origin != origin {
			t.Errorf("planner has %v from %q, want %v from %q", p.ceiling.factor, p.ceiling.origin, want, origin)
		}
	}

	m, err := ParseCeilingMultiplier(above.FloatString(precision), origin)
	if err == nil || !strings.Contains(err.Error(), "maximum") || m.factor != nil {
		t.Errorf("above maximum: got %v, %v, want refusal without a factor", m, err)
	}
}

func TestCeilingMultiplierRequiresPlainPositiveDecimalAndOrigin(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"", "0", "00.000", "-1", "+1", ".1", "1.", "1.0.0", "1e-1", "1/2", "0x1", "0_1", "0,1", "NaN", "Inf"} {
		if m, err := ParseCeilingMultiplier(raw, "test record"); err == nil || m.factor != nil {
			t.Errorf("%q: got %v, %v, want refusal", raw, m, err)
		}
	}
	for _, origin := range []string{"", " \t"} {
		if m, err := ParseCeilingMultiplier(MaxCeilingMultiplier, origin); err == nil || m.factor != nil {
			t.Errorf("origin %q: got %v, %v, want refusal", origin, m, err)
		}
	}
	var p Planner
	if err := WithCeilingMultiplier(CeilingMultiplier{})(&p); err == nil || p.ceiling.factor != nil {
		t.Errorf("unparsed multiplier gave %v, want refusal", err)
	}
}
