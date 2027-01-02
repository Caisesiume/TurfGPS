// Package parkingexportcmd publishes offline parking evidence.
package parkingexportcmd

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"

	"github.com/Caisesiume/TurfGPS/service/internal/parkingexport"
)

func pin(s string) (p [32]byte, ok bool) {
	if len(s) != hex.EncodedLen(len(p)) {
		return p, false
	}
	_, err := hex.Decode(p[:], []byte(s))
	return p, err == nil && hex.EncodeToString(p[:]) == s
}

func Run(args []string) error {
	worksheet := len(args) > 0 && args[0] == "worksheet"
	inventory := len(args) > 0 && args[0] == "inventory"
	if worksheet || inventory {
		args = args[1:]
	}
	var v parkingexport.Version
	f := flag.NewFlagSet("parking-export", flag.ContinueOnError)
	// Flag errors can echo arguments, including private paths.
	f.SetOutput(io.Discard)
	f.Int64Var(&v.Load, "load", 0, "map load ID")
	f.StringVar(&v.Extract, "extract", "", "extract SHA-256")
	f.StringVar(&v.Profile, "profile", "", "car profile")
	f.StringVar(&v.Tiles, "tiles", "", "tile version")
	f.StringVar(&v.Partition, "partition", "", "partition ID")
	out := f.String("out", "", "new publication directory, worksheet or engine file")
	if inventory {
		return runInventory(f, args, &v, out)
	}
	enginePath := f.String("engine", "", "engine inventory file")
	engineHash := f.String("engine-sha256", "", "independent engine SHA-256")
	var reviewPath, reviewHash string
	if !worksheet {
		f.StringVar(&reviewPath, "review", "", "private review input file")
		f.StringVar(&reviewHash, "review-sha256", "", "independent review input SHA-256")
	}
	if err := f.Parse(args); err != nil || f.NArg() != 0 || *out == "" || *enginePath == "" {
		return errors.New("invalid arguments: supply build identity, pinned engine, output and (for publication) pinned review")
	}
	ep, eok := pin(*engineHash)
	if !eok {
		return errors.New("expected independent engine SHA-256 in lowercase hex")
	}
	rp, rok := pin(reviewHash)
	if !worksheet && (!rok || reviewPath == "") {
		return errors.New("expected review and independent review SHA-256 in lowercase hex")
	}
	engine, err := os.Open(*enginePath)
	if err != nil {
		return errors.New("cannot open engine file")
	}
	if worksheet {
		data, err := parkingexport.Worksheet(v, engine, ep)
		if errors.Join(err, engine.Close()) != nil {
			return errors.New("worksheet preparation failed, check version, inventory and pin")
		}
		return writePrivate(*out, data, "worksheet")
	}
	review, err := os.Open(reviewPath)
	if err != nil {
		_ = engine.Close()
		return errors.New("cannot open review file")
	}
	bundle, err := parkingexport.Compile(v, engine, review, ep, rp)
	if errors.Join(err, engine.Close(), review.Close()) != nil {
		return errors.New("evidence compilation failed, check version, inputs and pins")
	}
	manifest, err := parkingexport.Manifest(v, parkingexport.Pins{
		Engine: ep, ReviewInput: rp,
		Turns: sha256.Sum256(bundle.Turns), Review: sha256.Sum256(bundle.Review),
	})
	if err != nil {
		return errors.New("cannot encode publication")
	}
	return publish(*out, bundle, manifest)
}

func runInventory(f *flag.FlagSet, args []string, v *parkingexport.Version, out *string) error {
	path := f.String("expansions", "", "engine expansions file")
	hash := f.String("expansions-sha256", "", "independent expansions SHA-256")
	if err := f.Parse(args); err != nil || f.NArg() != 0 || *path == "" || *out == "" {
		return errors.New("expected build identity, pinned expansions and new engine path")
	}
	expected, ok := pin(*hash)
	if !ok {
		return errors.New("expected independent expansions SHA-256 in lowercase hex")
	}
	file, err := os.Open(*path)
	if err != nil {
		return errors.New("cannot open expansions file")
	}
	data, err := parkingexport.Inventory(*v, file, expected)
	if errors.Join(err, file.Close()) != nil {
		return errors.New("inventory preparation failed, check version, expansions and pin")
	}
	return writePrivate(*out, data, "engine")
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

func writePrivate(path string, data []byte, kind string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("cannot create new " + kind + " file")
	}
	_, err = file.Write(data)
	if errors.Join(err, file.Close()) != nil {
		if os.Remove(path) != nil {
			return errors.New("write failed, incomplete " + kind + " may remain")
		}
		return errors.New("cannot write " + kind)
	}
	return nil
}
