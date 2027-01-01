package parkingexport

import (
	"crypto/sha256"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestCompilePinned(t *testing.T) {
	v := Version{3, strings.Repeat("a", 64), "auto", "tile42", "cut3"}
	header := "\t3\t" + v.Extract + "\tauto\ttile42\tcut3\t2\n"
	const a, b = "12\t0\t10\t11\t0\t1\t1", "14\t0\t11\t12\t0\t1\t1"
	engine := "engine-v1" + header + "2\t" + b + "\t-\n1\t" + a + "\t2\n"
	review := "review-input-v1" + header + "exit\t" + b + "\tfixture\tref2\nentry\t" + a + "\tfixture\tref1\n"
	hash := func(s string) [32]byte { return sha256.Sum256([]byte(s)) }
	ep, rp := hash(engine), hash(review)
	got, err := Compile(v, strings.NewReader(engine), strings.NewReader(review), ep, rp)
	if err != nil || string(got.Review) != "review-v1"+header+"entry\t"+a+"\nexit\t"+b+"\n" ||
		string(got.Turns) != "turns-v1"+strings.TrimSuffix(header, "2\n")+"1\n"+a+"\t"+b+"\n" {
		t.Fatalf("unexpected output %q, %q, %v", got.Review, got.Turns, err)
	}
	fail := func(t *testing.T, v Version, e, r io.Reader, p, q [32]byte) {
		t.Helper()
		got, err := Compile(v, e, r, p, q)
		if err == nil || got.Review != nil || got.Turns != nil {
			t.Fatalf("invalid input published %#v, %v", got, err)
		}
	}
	for name, input := range map[string]string{
		"alias":       strings.Replace(engine, "\t12\t0", "\t012\t0", 1),
		"cut":         strings.Replace(engine, "\t0\t1\t1\t2\n", "\t0\t2\t1\t2\n", 1),
		"negative":    strings.Replace(engine, "\t14\t", "\t-14\t", 1),
		"zeroHistory": strings.Replace(engine, "\t1\t1\t-", "\t1\t0\t-", 1),
		"truncated":   strings.Split(engine, "1\t"+a)[0],
		"trailing":    engine + "\n",
		"partition":   strings.Replace(engine, "cut3", "cut4", 1),
		"count":       strings.Replace(engine, "cut3\t2", "cut3\t02", 1),
		"large":       engine + strings.Repeat("1", 70000),
	} {
		t.Run(name, func(t *testing.T) { fail(t, v, strings.NewReader(input), strings.NewReader(review), hash(input), rp) })
	}
	fail(t, v, strings.NewReader(engine), strings.NewReader(review), rp, rp)
	fail(t, v, strings.NewReader(engine), strings.NewReader(strings.ReplaceAll(review, "fixture", "someone")), ep, rp)
	fail(t, v, nil, strings.NewReader(review), ep, rp)
	fail(t, v, strings.NewReader(engine), io.MultiReader(strings.NewReader(review), readFailure{}), ep, rp)
	for _, bad := range []Version{{0, v.Extract, "a", "t", "p"}, {1, "abc", "a", "t", "p"}, {1, v.Extract, "a", "t", "\r"}, {1, v.Extract, "a\tb", "t", "p"}} {
		if bad.valid() {
			t.Errorf("accepted invalid version %v", bad)
		}
	}
}

type readFailure struct{}

func (readFailure) Read([]byte) (int, error) { return 0, errors.New("source failed") }
