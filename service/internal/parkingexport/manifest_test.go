package parkingexport

import (
	"strings"
	"testing"
)

func TestManifestBinding(t *testing.T) {
	v := Version{42, strings.Repeat("a", 64), "car", "tiles", "cut"}
	p := Pins{Engine: [32]byte{1}, ReviewInput: [32]byte{2}, Turns: [32]byte{3}, Review: [32]byte{4}}
	data, err := Manifest(v, p)
	if err != nil || !VerifyManifest(data, v, p) {
		t.Fatalf("canonical manifest rejected: %v", err)
	}
	for _, bad := range [][]byte{nil, data[:len(data)-1], append(data, '\n'), append([]byte(" "), data...)} {
		if VerifyManifest(bad, v, p) {
			t.Fatal("accepted noncanonical bytes")
		}
	}
	invalid := func(v Version, p Pins) {
		t.Helper()
		if got, err := Manifest(v, p); err == nil || got != nil || VerifyManifest(nil, v, p) {
			t.Fatal("accepted invalid identity or missing pin")
		}
	}
	invalid(Version{}, p)
	other := v
	other.Load++
	if VerifyManifest(data, other, p) {
		t.Fatal("accepted another load")
	}
	for name, field := range map[string]*string{"extract": &v.Extract, "profile": &v.Profile, "tiles": &v.Tiles, "partition": &v.Partition} {
		old := *field
		*field = strings.Repeat("b", 64)
		if VerifyManifest(data, v, p) {
			t.Errorf("accepted changed %s", name)
		}
		*field = old
	}
	for name, field := range map[string]*[32]byte{"engine": &p.Engine, "review input": &p.ReviewInput, "turns": &p.Turns, "review": &p.Review} {
		old := *field
		field[31]++
		if VerifyManifest(data, v, p) {
			t.Errorf("accepted changed %s pin", name)
		}
		*field = [32]byte{}
		invalid(v, p)
		*field = old
	}
}
