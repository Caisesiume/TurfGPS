package parkingexportcmd

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestWorksheet(t *testing.T) {
	args, out := fixture(t)
	full := append([]string{"worksheet"}, args...)
	args = full[:len(full)-4]
	for _, bad := range [][]string{full, args[:len(args)-2], args[0:1]} {
		checkWorksheetRefusal(t, bad, out)
	}
	for flag, wrong := range map[string]string{
		"-load": "43", "-extract": strings.Repeat("b", 64), "-tiles": "other", "-profile": "other", "-partition": "other", "-engine-sha256": strings.Repeat("0", 64),
	} {
		for _, val := range []string{"", wrong} {
			bad := slices.Clone(args)
			bad[value(args, flag)] = val
			checkWorksheetRefusal(t, bad, out)
		}
	}
	if err := Run(args); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil || !strings.HasPrefix(string(b), "review-worksheet-v1\t") {
		t.Fatalf("worksheet %q %v", b, err)
	}
	if err := os.WriteFile(out, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if Run(args) == nil {
		t.Fatal("overwrote worksheet")
	}
	if b, err := os.ReadFile(out); err != nil || string(b) != "keep" {
		t.Fatal("changed worksheet")
	}
}

func checkWorksheetRefusal(t *testing.T, args []string, out string) {
	t.Helper()
	if Run(args) == nil {
		t.Fatal("accepted invalid worksheet arguments")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("unexpected output")
	}
}
