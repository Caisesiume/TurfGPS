// Command elevation-load prepares a publication on a local build database.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	path := flag.String("manifest", "", "sorted local GLO-30 SHA256SUMS file")
	digest := flag.String("sha256", "", "trusted lowercase SHA-256 of the manifest")
	flag.Parse()
	if *path == "" || *digest == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*path, *digest); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(path, digest string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	pool, err := pgxpool.New(ctx, "host=127.0.0.1 dbname=turfgps_elevation_build")
	if err != nil {
		return err
	}
	defer pool.Close()
	n, err := elevation.Load(ctx, pool, path, digest)
	if err != nil {
		return err
	}
	fmt.Printf("manifest=%s blocks=%d\n", digest, n)
	return nil
}
