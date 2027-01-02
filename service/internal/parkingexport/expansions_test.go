package parkingexport

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func TestInventoryExpansions(t *testing.T) {
	v := Version{42, strings.Repeat("a", 64), "car", "tiles", "cuts"}
	const first = "1\t10\t0\t1\t2\t0\t1\t1\t2\t-\t0\n"
	const second = "2\t10\t0\t1\t2\t1\t2\t1\t3,4\t-\t0\n"
	const third = "3\t11\t0\t2\t3\t0\t1\t1\t-\t-\t1\n"
	const fourth = "4\t11\t0\t2\t3\t0\t1\t2\t-\t-\t1\n"
	data := v.prefix("expansions-v1") + "4\n" + first + second + third + fourth
	convert := func(s string) ([]byte, error) {
		return Inventory(v, strings.NewReader(s), sha256.Sum256([]byte(s)))
	}
	for _, s := range []string{data, strings.Replace(data, "3,4\t-\t0", "-\t3,4\t1", 1)} {
		if got, err := convert(s); err != nil || len(got) == 0 {
			t.Fatalf("valid inventory: %v", err)
		}
	}
	for name, edit := range map[string][2]string{
		"wrong kind":           {"expansions-v1", "engine-v1"},
		"noncanonical count":   {"cuts\t4", "cuts\t04"},
		"huge count":           {"cuts\t4", "cuts\t9223372036854775807"},
		"truncated":            {fourth, ""},
		"excess":               {fourth, fourth + fourth},
		"extra field":          {fourth, strings.TrimSuffix(fourth, "\n") + "\tapproved\n"},
		"missing bit":          {"3,4\t-\t0\n", "3,4\t-\n"},
		"invalid bit":          {"3,4\t-\t0", "3,4\t-\tfalse"},
		"implicit dead end":    {"-\t-\t1", "-\t-\t0"},
		"unordered sources":    {third + fourth, fourth + third},
		"noncanonical source":  {first, "0" + first},
		"bad state":            {"\t10\t", "\t010\t"},
		"history reset":        {second, "2\t10\t0\t1\t2\t1\t2\t2\t3,4\t-\t0\n"},
		"missing continuation": {"\t2\t-\t0\n", "\t-\t2\t1\n"},
		"conflict":             {"3,4\t-", "3,4\t4"},
		"unordered allowed":    {"3,4", "4,3"},
		"unordered denied":     {"3,4\t-\t0", "-\t4,3\t1"},
		"empty list":           {"3,4\t-", "3,4\t"},
		"bad denial":           {"3,4\t-", "3\t04"},
		"trailing comma":       {"3,4", "3,4,"},
		"long record":          {"3,4", strings.Repeat("3", 65536)},
	} {
		t.Run(name, func(t *testing.T) {
			s := strings.Replace(data, edit[0], edit[1], 1)
			if got, err := convert(s); err == nil || got != nil {
				t.Fatalf("accepted invalid inventory: %q, %v", got, err)
			}
		})
	}
}
