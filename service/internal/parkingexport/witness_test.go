package parkingexport

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func TestEngineWitnesses(t *testing.T) {
	v := Version{1, strings.Repeat("a", 64), "auto", "build", "partition"}
	const rows = "1\t11\t0\t1\t3\t0\t1\t1\t3\n2\t12\t0\t2\t3\t0\t1\t1\t4\n3\t13\t0\t3\t4\t0\t1\t2\t5\n4\t13\t0\t3\t4\t0\t1\t1\t5,6\n5\t15\t0\t4\t5\t0\t1\t1\t-\n6\t14\t0\t4\t6\t0\t1\t1\t-\n"
	engine := []byte(v.prefix("engine-v1") + "6\n" + rows)
	pin := sha256.Sum256(engine)
	states, _, err := ReadTurns(strings.NewReader(string(engine)), v)
	if err != nil {
		t.Fatal(err)
	}
	path := func(ids ...int) []State {
		var out []State
		for _, i := range ids {
			out = append(out, states[i])
		}
		return out
	}
	a, b, c := path(1, 3, 5), path(2, 4, 5), path(2, 4, 6)
	if err := CheckWitnesses(v, engine, pin, [][]State{a, b, c}); err != nil {
		t.Fatal(err)
	}
	for name, paths := range map[string][][]State{
		"omitted straight": {a, c},
		"unpublished turn": {a, b, c, path(1, 3, 6)},
		"reset history":    {a, b, c, path(1, 4, 6)},
		"no approach":      {a, b, path(4, 6)},
		"unknown":          {a, b, c, path(1, 7)},
		"empty":            {a, b, c, nil},
	} {
		t.Run(name, func(t *testing.T) {
			if CheckWitnesses(v, engine, pin, paths) == nil {
				t.Fatal("accepted inconsistent witnesses")
			}
		})
	}
	if CheckWitnesses(v, engine, [32]byte{}, [][]State{a, b, c}) == nil {
		t.Fatal("ignored pin")
	}
}
