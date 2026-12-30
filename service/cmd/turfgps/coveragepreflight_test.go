package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
)

func TestCoveragePreflightCommand(t *testing.T) {
	const child = "TURFGPS_TEST_COVERAGE_PREFLIGHT"
	if os.Getenv(child) == "1" {
		os.Args = append([]string{"turfgps"}, flag.Args()...)
		main()
		return
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("a", 64)
	plan := "direct\t8\t" + sha + "\nsite\t3\t57.00001\t11\t42\t57\t11\tservice-road\tw\t42\tunknown\n"
	check := func(wantErr string, extra ...string) []byte {
		t.Helper()
		args := []string{"-test.run=^TestCoveragePreflightCommand$", "--", "coverage-preflight", "-load-id", "8", "-expected-sha256", sha}
		cmd := exec.CommandContext(t.Context(), exe, append(args, extra...)...)
		// No enforcement settings, and no listener even if dispatch regresses.
		cmd.Env = []string{child + "=1", config.EnvListenAddr + "=invalid"}
		cmd.Stdin = strings.NewReader(plan)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || !strings.Contains(stderr.String(), wantErr) {
			t.Fatalf("want exit 1 with %q, got %v, %s", wantErr, err, stderr.String())
		}
		return out
	}
	if out := check("coverage findings"); !json.Valid(out) || !bytes.Contains(out, []byte("obstacle unavailable")) {
		t.Fatalf("expected offline findings on stdout, got %s", out)
	}
	if out := check("pipe one plan to stdin", "plan.tsv"); len(out) != 0 {
		t.Fatalf("unexpected report for positional input: %s", out)
	}
}
