package parkingexport

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// Pins identifies the two build inputs and their sanitized outputs by SHA-256.
type Pins struct {
	Engine, ReviewInput, Turns, Review [32]byte
}

// Manifest encodes the canonical publication.json, including its final newline.
func Manifest(v Version, p Pins) ([]byte, error) {
	var zero [32]byte
	if !v.valid() || p.Engine == zero || p.ReviewInput == zero || p.Turns == zero || p.Review == zero {
		return nil, errors.New("invalid publication identity or missing digest")
	}
	data, err := json.Marshal(map[string]any{
		"load": v.Load, "extract": v.Extract, "profile": v.Profile, "tiles": v.Tiles, "partition": v.Partition,
		"engine_sha256":       fmt.Sprintf("%x", p.Engine),
		"review_input_sha256": fmt.Sprintf("%x", p.ReviewInput),
		"turns_sha256":        fmt.Sprintf("%x", p.Turns),
		"review_sha256":       fmt.Sprintf("%x", p.Review),
	})
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// VerifyManifest requires an independently supplied version and pins.
// Matching bytes do not identify the publisher or verify the TSV contents.
func VerifyManifest(data []byte, v Version, p Pins) bool {
	want, err := Manifest(v, p)
	return err == nil && bytes.Equal(data, want)
}
