package planner

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"io"
	"strconv"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/parkingexport"
)

// Supplied independently by the trusted map build. In particular, never
// compute the expected digests from files presented for this decision.
type parkingPublication struct {
	partition string
	pins      parkingexport.Pins
}

// Check both publications on a copy. Failed or stale imports cannot leave
// one half of a previous review attached to a later comparison.
func (g warnedParkingGraph) provesPublishedBound(m parkingPublication, manifest []byte, review, turns io.Reader, start warnedStart, base warnedTraversal, stops []warnedProofStop, drives []warnedTraversal) bool {
	if review == nil || turns == nil || !g.complete || !g.origins.complete || m.partition != g.partition {
		return false
	}
	v := parkingexport.Version{
		Load: g.load.ID, Extract: g.load.SHA256, Profile: g.version.profile,
		Tiles: g.version.tiles, Partition: m.partition,
	}
	if !parkingexport.VerifyManifest(manifest, v, m.pins) {
		return false
	}
	h := sha256.New()
	var ok bool
	g.reviewed, ok = readParkingReview(io.TeeReader(review, h), g, m.partition)
	if !ok || !bytes.Equal(h.Sum(nil), m.pins.Review[:]) || !g.matchesEntrances() {
		return false
	}
	h.Reset()
	g.published, ok = readParkingTurns(io.TeeReader(turns, h), g, m.partition)
	return ok && bytes.Equal(h.Sum(nil), m.pins.Turns[:]) && g.provesBound(start, base, stops, drives)
}

// One bounded line at a time. Never allocate from the declared count.
func scanParkingArtifact(r io.Reader, g warnedParkingGraph, partition, kind string, row func([]string) bool) bool {
	if r == nil || g.load.ID <= 0 || len(g.load.SHA256) != 64 ||
		strings.Trim(g.load.SHA256, "0123456789abcdef") != "" {
		return false
	}
	scan := bufio.NewScanner(r)
	if !scan.Scan() {
		return false
	}
	header := strings.Split(scan.Text(), "\t")
	want := [...]string{kind + "-v1", strconv.FormatInt(g.load.ID, 10), g.load.SHA256, g.version.profile, g.version.tiles, partition}
	if len(header) != len(want)+1 {
		return false
	}
	for i, field := range want {
		if field == "" || strings.TrimSpace(field) != field || header[i] != field {
			return false
		}
	}
	count := header[len(want)]
	left, err := strconv.Atoi(count)
	if err != nil || left < 0 || strconv.Itoa(left) != count {
		return false
	}
	for scan.Scan() {
		if left == 0 || !row(strings.Split(scan.Text(), "\t")) {
			return false
		}
		left--
	}
	return left == 0 && scan.Err() == nil
}

func parkingState(g warnedParkingGraph, fields []string) (parkingTurnState, bool) {
	var v [7]int64
	if len(fields) != len(v) {
		return parkingTurnState{}, false
	}
	for i, s := range fields {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 || strconv.FormatInt(n, 10) != s {
			return parkingTurnState{}, false
		}
		v[i] = n
	}
	// Source identifiers are int64. The remaining fields must fit local int.
	for _, i := range [...]int{1, 4, 5, 6} {
		if int64(int(v[i])) != v[i] {
			return parkingTurnState{}, false
		}
	}
	p := warnedInterval{warnedArc{v[0], int(v[1]), v[2], v[3]}, int(v[4]), int(v[5])}
	return parkingTurnState{p, int(v[6])}, v[6] > 0 && g.knownPart(p)
}
