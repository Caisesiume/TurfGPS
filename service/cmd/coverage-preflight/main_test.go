package coveragepreflight

import (
	"bytes"
	"strings"
	"testing"
)

func TestSyntheticPlan(t *testing.T) {
	sha := strings.Repeat("a", 64)
	args := []string{"-load-id", "8", "-expected-sha256", sha}
	plan := "direct\t8\t" + sha + "\r\nsite\t3\t57.00001\t11\t42\t57\t11\tservice-road\tw\t42\tunknown\r\n"
	var out bytes.Buffer
	if err := Run(args, strings.NewReader(plan), &out); err == nil || !strings.Contains(out.String(), "missing compatible ground profile") || !strings.Contains(out.String(), "obstacle unavailable") {
		t.Fatalf("%v %s", err, out.String())
	}
	for _, bad := range [][]string{
		{"-load-id", "9", "-expected-sha256", sha},
		{"-load-id", "8", "-expected-sha256", strings.Repeat("b", 64)},
		append(args, "-survey", "unpaired"),
	} {
		out.Reset()
		if err := Run(bad, strings.NewReader(plan), &out); err == nil || out.Len() != 0 {
			t.Fatalf("accepted %v", bad)
		}
	}
}
