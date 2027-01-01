package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Caisesiume/TurfGPS/service/internal/parkingexport"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "parking-export:", err)
		os.Exit(1)
	}
}

func pin(s string) (p [32]byte, ok bool) {
	if len(s) != hex.EncodedLen(len(p)) {
		return p, false
	}
	_, err := hex.Decode(p[:], []byte(s))
	return p, err == nil && hex.EncodeToString(p[:]) == s
}

func run(args []string) error {
	var v parkingexport.Version
	f := flag.NewFlagSet("parking-export", flag.ContinueOnError)
	// Flag errors can echo arguments, including private paths.
	f.SetOutput(io.Discard)
	f.Int64Var(&v.Load, "load", 0, "map load ID")
	f.StringVar(&v.Extract, "extract", "", "extract SHA-256")
	f.StringVar(&v.Profile, "profile", "", "car profile")
	f.StringVar(&v.Tiles, "tiles", "", "tile version")
	f.StringVar(&v.Partition, "partition", "", "partition ID")
	enginePath := f.String("engine", "", "engine inventory file")
	reviewPath := f.String("review", "", "private review input file")
	engineHash := f.String("engine-sha256", "", "independent engine SHA-256")
	reviewHash := f.String("review-sha256", "", "independent review input SHA-256")
	out := f.String("out", "", "new publication directory")
	if err := f.Parse(args); err != nil || f.NArg() != 0 || *out == "" || *enginePath == "" || *reviewPath == "" {
		return errors.New("expected -load -extract -profile -tiles -partition -engine -review -engine-sha256 -review-sha256 -out")
	}
	ep, eok := pin(*engineHash)
	rp, rok := pin(*reviewHash)
	if !eok || !rok {
		return errors.New("both independent SHA-256 pins must be 64 lowercase hex digits")
	}
	engine, err := os.Open(*enginePath)
	if err != nil {
		return errors.New("cannot open engine file")
	}
	review, err := os.Open(*reviewPath)
	if err != nil {
		_ = engine.Close()
		return errors.New("cannot open review file")
	}
	bundle, err := parkingexport.Compile(v, engine, review, ep, rp)
	if errors.Join(err, engine.Close(), review.Close()) != nil {
		return errors.New("evidence compilation failed, check version, inputs and pins")
	}
	manifest, err := json.Marshal(map[string]any{
		"load": v.Load, "extract": v.Extract, "profile": v.Profile, "tiles": v.Tiles, "partition": v.Partition,
		"engine_sha256": *engineHash, "review_input_sha256": *reviewHash,
		"turns_sha256":  fmt.Sprintf("%x", sha256.Sum256(bundle.Turns)),
		"review_sha256": fmt.Sprintf("%x", sha256.Sum256(bundle.Review)),
	})
	if err != nil {
		return errors.New("cannot encode publication")
	}
	return publish(*out, bundle, append(manifest, '\n'))
}

func publish(out string, b parkingexport.Bundle, manifest []byte) (err error) {
	stage, err := os.MkdirTemp(filepath.Dir(out), ".parking-export-")
	if err != nil {
		return errors.New("cannot create staging directory")
	}
	defer func() {
		if stage != "" && os.RemoveAll(stage) != nil {
			err = errors.Join(err, errors.New("could not remove publication staging directory"))
		}
	}()
	for name, data := range map[string][]byte{"turns.tsv": b.Turns, "review.tsv": b.Review, "publication.json": manifest} {
		if err := os.WriteFile(filepath.Join(stage, name), data, 0600); err != nil {
			return errors.New("cannot stage publication")
		}
	}
	if _, err := os.Lstat(out); !errors.Is(err, os.ErrNotExist) {
		return errors.New("output must be a new directory")
	}
	if err := os.Rename(stage, out); err != nil {
		return errors.New("cannot publish directory")
	}
	stage = ""
	return nil
}
