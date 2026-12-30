// Command coverage-preflight compares one offline plan with pinned reviews.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, in io.Reader, out io.Writer) error {
	var load planner.AccessLoad
	var files elevation.ReviewFiles
	flags := flag.NewFlagSet("coverage-preflight", flag.ContinueOnError)
	flags.Int64Var(&load.ID, "load-id", 0, "published map load ID")
	flags.StringVar(&load.SHA256, "expected-sha256", "", "published PBF SHA-256")
	bind := func(name string, f *elevation.ReviewPin) {
		flags.StringVar(&f.Path, name, "", "local reviewed TSV")
		flags.StringVar(&f.SHA256, name+"-sha256", "", "independent file SHA-256")
	}
	bind("stops", &files.Stops)
	bind("survey", &files.Survey)
	bind("clearance", &files.Clearance)
	bind("obstacles", &files.Obstacles)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || load.ID <= 0 || load.SHA256 == "" {
		return errors.New("supply -load-id and -expected-sha256 and pipe one plan to stdin")
	}
	data, err := io.ReadAll(io.LimitReader(in, (4<<20)+1))
	if err != nil {
		return err
	}
	report, err := elevation.Preflight(context.Background(), load, string(data), files)
	if err != nil {
		return err
	}
	result := struct {
		PlanSHA256                                                  string
		StopsSHA256, SurveySHA256, ClearanceSHA256, ObstaclesSHA256 string
		elevation.CoverageReport
	}{fmt.Sprintf("%x", sha256.Sum256(data)), files.Stops.SHA256, files.Survey.SHA256, files.Clearance.SHA256, files.Obstacles.SHA256, report}
	if err := json.NewEncoder(out).Encode(result); err != nil {
		return err
	}
	if len(report.Findings) > 0 {
		return fmt.Errorf("%d coverage findings", len(report.Findings))
	}
	return nil
}
