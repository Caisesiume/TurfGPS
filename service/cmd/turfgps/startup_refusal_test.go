package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
)

// Synthetic values for an isolated process without a routing engine.
// Exercise parsing without setting deployment policy.
func testEnforcement() map[string]string {
	const origin = "synthetic startup test"
	return map[string]string{
		config.EnvUncertainBound:       "1ns",
		config.EnvUncertainBoundOrigin: origin,
		config.EnvGradient:             "1",
		config.EnvGradientOrigin:       origin,
		config.EnvEndTolerance:         "0",
		config.EnvEndToleranceOrigin:   origin,
	}
}

// Reach a deliberate later startup error only with a complete register.
// The child cannot bind a listener even when the enforcement guard regresses.
func TestEnforcementAtStartup(t *testing.T) {
	const child = "TURFGPS_TEST_STARTUP"
	if os.Getenv(child) == "1" {
		main()
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	check := func(env map[string]string, want string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestEnforcementAtStartup$")
		cmd.Env = []string{child + "=1", config.EnvListenAddr + "=invalid"}
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		out, err := cmd.CombinedOutput()
		reachedListen := strings.Contains(string(out), config.EnvListenAddr)
		if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 ||
			!strings.Contains(string(out), want) || reachedListen != (want == config.EnvListenAddr) {
			t.Fatalf("want refusal naming %s, got %v, %s", want, err, out)
		}
	}
	check(nil, config.EnvEndTolerance)
	for name := range testEnforcement() {
		env := testEnforcement()
		delete(env, name)
		check(env, name)
	}
	for k, v := range map[string]string{
		config.EnvGradient:       "NaN",
		config.EnvUncertainBound: "-1m",
		config.EnvEndTolerance:   "-1",
	} {
		env := testEnforcement()
		env[k] = v
		check(env, k)
	}
	check(testEnforcement(), config.EnvListenAddr)
}
