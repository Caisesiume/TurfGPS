//go:build valhalla

package valhalla

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	bidirectionalWay = 1120528326
	deadEndNode      = 14774902
	junctionNode     = 725616316
)

type bidirectionalSource struct {
	way    osmpbf.Way
	points map[int64]planner.Point
}

func (*bidirectionalSource) Header(osmpbf.Header) error     { return nil }
func (*bidirectionalSource) Relation(osmpbf.Relation) error { return nil }

func (s *bidirectionalSource) Node(n osmpbf.Node) error {
	if n.ID == deadEndNode || n.ID == junctionNode {
		s.points[n.ID] = planner.Point{Latitude: n.Latitude, Longitude: n.Longitude}
	}
	return nil
}

func (s *bidirectionalSource) Way(w osmpbf.Way) error {
	if w.ID == bidirectionalWay {
		s.way = w
	}
	return nil
}

func TestParkingBidirectionalCarWitness(t *testing.T) {
	data, err := os.ReadFile(requiredEnv(t, "TURFGPS_TEST_ACT_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	if digest := fmt.Sprintf("%x", sha256.Sum256(data)); digest != historySHA256 {
		t.Fatalf("unexpected extract SHA-256 %s", digest)
	}
	source := bidirectionalSource{points: make(map[int64]planner.Point)}
	if err := osmpbf.Read(bytes.NewReader(data), &source); err != nil {
		t.Fatal(err)
	}
	wantTags := map[string]string{
		"highway": "tertiary", "lit": "yes", "maxspeed": "50",
		"oneway": "no", "parking:both": "no", "surface": "asphalt",
	}
	wantPoints := map[int64]planner.Point{
		deadEndNode:  {Latitude: 57.6997951, Longitude: 11.9852052},
		junctionNode: {Latitude: 57.6997052, Longitude: 11.9849981},
	}
	w := source.way
	if w.ID != bidirectionalWay || !slices.Equal(w.Nodes, []int64{deadEndNode, junctionNode}) ||
		!maps.Equal(w.Tags, wantTags) || !maps.Equal(source.points, wantPoints) {
		t.Fatalf("unexpected source way %+v or nodes %+v", w, source.points)
	}

	// Check geometry only. Neither traversal establishes permission to stop.
	ways := map[int64]osmpbf.Way{w.ID: w}
	for _, want := range []Segment{
		{Way: bidirectionalWay, Index: 0, From: deadEndNode, To: junctionNode},
		{Way: bidirectionalWay, Index: 0, From: junctionNode, To: deadEndNode},
	} {
		t.Run(fmt.Sprintf("%d-to-%d", want.From, want.To), func(t *testing.T) {
			engine, err := New(engineUnderTest(t), 30*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			route, err := engine.Route(t.Context(), source.points[want.From], source.points[want.To], nil)
			if err != nil {
				t.Fatalf("Route for %+v: %v", want, err)
			}
			path, err := DirectedPath(route.Edges, ways, source.points)
			if err != nil || len(path) != 1 || path[0] != want {
				t.Fatalf("DirectedPath(%+v) = %+v, %v; want only %+v", route.Edges, path, err, want)
			}
		})
	}
}
