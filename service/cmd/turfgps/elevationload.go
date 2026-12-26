package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/jackc/pgx/v5/pgxpool"
)

// loadElevation prepares a publication on a dedicated local build database.
func loadElevation(args []string) error {
	flags := flag.NewFlagSet("load-elevation", flag.ContinueOnError)
	path := flags.String("manifest", "", "sorted local GLO-30 SHA256SUMS file")
	digest := flags.String("sha256", "", "trusted lowercase SHA-256 of the manifest")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *path == "" || *digest == "" || flags.NArg() != 0 {
		return fmt.Errorf("expected -manifest FILE -sha256 DIGEST")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	pool, err := pgxpool.New(ctx, "host=127.0.0.1 dbname=turfgps_elevation_build")
	if err != nil {
		return err
	}
	defer pool.Close()
	n, err := elevation.Load(ctx, pool, *path, *digest)
	if err != nil {
		return err
	}
	fmt.Printf("manifest=%s blocks=%d\n", *digest, n)
	return nil
}
