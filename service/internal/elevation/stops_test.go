package elevation

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const walkStop = "3\t57.001\t11\t42\t57\t11\tservice-walk\troadside\tfield-27\n"
const directStop = "3\t57.00001\t11\t42\t57\t11\tservice-direct\troadside\tfield-27\n" +
	"ground\tclear\tclear\tconflicts-clear\tknown-surface\tcomplete-compatible\tprofile-2\n" +
	"way\t73\tarea:highway=service\tsurface=asphalt\n" +
	"1\t56.999\t10.999\n2\t57.001\t10.999\n3\t57.001\t11.001\n4\t56.999\t11.001\n1\t56.999\t10.999\n"

func stopData(rows string) string { return "stops-v1\t8\t" + surveyLoad.SHA256 + "\n" + rows }
func readStops(t *testing.T, rows string) *Stops {
	t.Helper()
	path, digest := surveyFile(t, stopData(rows))
	s, err := OpenStops(path, digest, surveyLoad)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func reviewedSite() planner.GroundSite {
	return planner.GroundSite{Load: surveyLoad, ZoneID: 3, Target: planner.Point{Latitude: 57.00001, Longitude: 11},
		Stop: planner.StoppingPosition{At: planner.Point{Latitude: 57, Longitude: 11}, DrivingWayID: 42,
			Feature: planner.StopFeature{Kind: planner.MappedServiceRoad, OSMType: "w", OSMID: 42, Restriction: planner.NoRestrictionRecorded}}}
}

func TestStopsWalking(t *testing.T) {
	ctx := t.Context()
	s := readStops(t, walkStop)
	checks := planner.AccessChecks{Excluded: s.Excluded, Manoeuvre: s.Manoeuvre}.WithRouteServiceStops(s.CheckGround)
	site := reviewedSite()
	site.Target.Latitude = 57.001
	z := corridor.Zone{ID: 3, Latitude: 57.001, Longitude: 11}
	pos := site.Stop
	check := func(zone corridor.Zone, p planner.StoppingPosition, want bool) {
		t.Helper()
		if got, err := checks.Excluded(ctx, zone, p); err != nil || got != want {
			t.Errorf("%+v %+v excluded=%v err=%v", zone, p, got, err)
		}
	}
	check(z, pos, false)
	before := pos
	before.DrivingWayID = 0
	check(z, before, false)
	for _, p := range []planner.StoppingPosition{pos, before} {
		other := z
		other.ID++
		check(other, p, true)
		other = z
		other.Longitude += 0.000001
		check(other, p, true)
		for _, change := range []func(*planner.StoppingPosition){
			func(v *planner.StoppingPosition) { v.DrivingWayID++ },
			func(v *planner.StoppingPosition) { v.At.Latitude += 0.000001 },
			func(v *planner.StoppingPosition) { v.Feature.OSMID = 0 },
			func(v *planner.StoppingPosition) { v.Feature.OSMID++ },
			func(v *planner.StoppingPosition) { v.Feature.OSMType = "n" },
			func(v *planner.StoppingPosition) { v.Feature.Kind = planner.MappedParking },
			func(v *planner.StoppingPosition) { v.Feature.Restriction = planner.RestrictionRecorded },
		} {
			bad := p
			change(&bad)
			check(z, bad, true)
			if m, err := s.Manoeuvre(ctx, bad); err == nil || m != 0 {
				t.Errorf("priced %+v", bad)
			}
		}
	}
	if m, err := checks.Manoeuvre(ctx, pos); err != nil || m != planner.Roadside {
		t.Fatal(m, err)
	}
	if _, err := s.Manoeuvre(ctx, before); err == nil {
		t.Fatal("priced unresolved stop")
	}
	if g, err := s.CheckGround(ctx, site); err != nil || g != (planner.GroundEvidence{}) {
		t.Fatal(g, err)
	}
	s = readStops(t, strings.Replace(walkStop, "service-walk\troadside", "exclude\t-", 1))
	if blocked, err := s.Excluded(ctx, z, pos); !blocked || err != nil {
		t.Fatal(blocked, err)
	}
	if _, err := s.Manoeuvre(ctx, pos); err == nil {
		t.Fatal("priced refusal")
	}
}

func TestStopsGround(t *testing.T) {
	s := readStops(t, directStop)
	ctx := t.Context()
	site := reviewedSite()
	g, err := s.CheckGround(ctx, site)
	if err != nil || g.Site != site || !g.Drivable || !g.KnownSurface || !g.ConflictsClear || !g.CompleteProfile || !g.CompatibleTerrain || g.SharedCellOnly || g.Structures != planner.StructuresClear || g.Barriers != planner.BarriersClear || g.Geometry == nil || g.Geometry.Load != site.Load {
		t.Fatal(g, err)
	}
	way := g.Geometry.Ways[73]
	if surface, ok := planner.GroundWay(site.Load, way); !ok || g.Surface != surface {
		t.Fatal("missing mapped surface")
	}
	way.Tags["layer"] = "1"
	way.Nodes[0] = 0
	delete(g.Geometry.Nodes, 1)
	delete(g.Geometry.Ways, 73)
	again, err := s.CheckGround(ctx, site)
	if err != nil || again.Geometry.Nodes[1].ID != 1 || again.Geometry.Ways[73].Nodes[0] != 1 || again.Geometry.Ways[73].Tags["layer"] != "" {
		t.Fatal("mutable evidence", err)
	}
	for _, change := range []func(*planner.GroundSite){
		func(v *planner.GroundSite) { v.ZoneID++ },
		func(v *planner.GroundSite) { v.Target.Longitude += 0.000001 },
		func(v *planner.GroundSite) { v.Stop.DrivingWayID = 0 },
		func(v *planner.GroundSite) { v.Stop.Feature.Restriction = 0 },
		func(v *planner.GroundSite) { v.Stop.At.Latitude += 0.000001 },
	} {
		bad := site
		change(&bad)
		if got, _ := s.CheckGround(ctx, bad); got != (planner.GroundEvidence{}) {
			t.Errorf("reused evidence for %+v", bad)
		}
	}
	site.Load.ID++
	if _, err := s.CheckGround(ctx, site); err == nil {
		t.Fatal("different load")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.CheckGround(ctx, site); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.Manoeuvre(ctx, site.Stop); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if ok, err := s.Excluded(ctx, corridor.Zone{}, site.Stop); !ok || !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestStopsPublication(t *testing.T) {
	path, digest := surveyFile(t, stopData(walkStop))
	for _, load := range []planner.AccessLoad{{ID: 9, SHA256: surveyLoad.SHA256}, {ID: 8, SHA256: strings.Repeat("b", 64)}, {ID: 0, SHA256: surveyLoad.SHA256}, {ID: 8, SHA256: "bad"}} {
		if s, err := OpenStops(path, digest, load); s != nil || err == nil {
			t.Errorf("accepted load %+v", load)
		}
	}
	for _, bad := range []string{"", strings.Repeat("c", 64), strings.ToUpper(digest)} {
		if s, err := OpenStops(path, bad, surveyLoad); s != nil || err == nil {
			t.Error("accepted invalid digest")
		}
	}
	reject := func(data string) {
		t.Helper()
		path, digest := surveyFile(t, data)
		if s, err := OpenStops(path, digest, surveyLoad); s != nil || err == nil {
			t.Errorf("accepted %q", data)
		}
	}
	reject(stopData(""))
	reject(stopData(walkStop + "\n"))
	reject(stopData(walkStop + walkStop))
	reject(stopData(walkStop + directStop))
	reject(stopData(walkStop + strings.Replace("4"+walkStop[1:], "roadside", "intersection", 1)))
	reject(stopData(directStop + strings.Replace("4"+directStop[1:], "asphalt", "paved", 1)))
	reject(stopData(directStop + strings.Replace("4"+directStop[1:], "57.001", "57.002", 1)))
	reject(stopData(walkStop + strings.Replace(walkStop, "service-walk", "exclude", 1)))
	// Both endpoints are inside, but an inward notch cuts the link.
	reject(stopData(strings.Replace(directStop, "4\t56.999", "5\t57.000006\t11.001\n6\t57.000005\t10.9999\n7\t57.000004\t11.001\n4\t56.999", 1)))
	for _, change := range [][2]string{
		{"stops-v1", "stops-v3"}, {"\n", "\r\n"}, {"\n3\t", "\n0\t"}, {"\n3\t", "\n2147483648\t"},
		{"57.00001", "57.00001000000000001"}, {"57.00001", "NaN"}, {"57.00001", "91"}, {"57.00001", "57.002"},
		{"\t42\t", "\t042\t"}, {"\t42\t", "\t0\t"}, {"\t57\t", "\t-0\t"}, {"service-direct", "yes"},
		{"roadside", "-"}, {"field-27", ""}, {"clear", "unknown"}, {"conflicts-clear", "unknown"}, {"known-surface", "unknown"},
		{"complete-compatible", "cell-only"}, {"profile-2", "field-27"}, {"area:highway=service", "surface=asphalt"},
		{"surface=asphalt", "layer=1"}, {"surface=asphalt", "access=private"}, {"surface=asphalt", "area:highway=service"},
		{"1\t56.999", "1\t56.998"}, {"2\t57.001", "3\t57.001"}, {"3\t57.001\t11.001", "3\t56.999\t11.001"},
		{"way\t73", "way\t0"}, {"10.999", "11"}, {"surface=asphalt", "name=bad\x00tag"}, {"surface=asphalt", "name=bad\xfftag"},
	} {
		data := stopData(directStop)
		bad := strings.Replace(data, change[0], change[1], 1)
		if bad == data {
			t.Fatal("ineffective fixture", change)
		}
		reject(bad)
	}
	reject(stopData(strings.TrimSuffix(directStop, "1\t56.999\t10.999\n")))
}

func TestStopsSharedPosition(t *testing.T) {
	s := readStops(t, directStop+"4"+walkStop[1:])
	site := reviewedSite()
	site.ZoneID = 4
	site.Target.Latitude = 57.001
	z := corridor.Zone{ID: 4, Latitude: 57.001, Longitude: 11}
	if blocked, err := s.Excluded(t.Context(), z, site.Stop); blocked || err != nil {
		t.Fatal(blocked, err)
	}
	if g, err := s.CheckGround(t.Context(), site); err != nil || g != (planner.GroundEvidence{}) {
		t.Fatal("borrowed direct review", err)
	}
}

func TestStopsTimingContext(t *testing.T) {
	for name, want := range map[string]planner.Manoeuvre{"intersection": planner.ViaIntersection, "parking-or-rest": planner.ParkingOrRest} {
		s := readStops(t, strings.Replace(walkStop, "roadside", name, 1))
		if got, err := s.Manoeuvre(t.Context(), reviewedSite().Stop); err != nil || got != want {
			t.Fatal(name, got, err)
		}
	}
}

func TestStopsUnavailable(t *testing.T) {
	site := reviewedSite()
	zone := corridor.Zone{ID: site.ZoneID, Latitude: site.Target.Latitude, Longitude: site.Target.Longitude}
	for _, s := range []*Stops{nil, {}} {
		if blocked, err := s.Excluded(t.Context(), zone, site.Stop); !blocked || err == nil {
			t.Fatal(blocked, err)
		}
		if m, err := s.Manoeuvre(t.Context(), site.Stop); m != 0 || err == nil {
			t.Fatal(m, err)
		}
		if g, err := s.CheckGround(t.Context(), site); g != (planner.GroundEvidence{}) || err == nil {
			t.Fatal(g, err)
		}
	}
}

const parkingWalk = "3\t57.001\t11\t42\t57\t11\tparking-walk\tparking-or-rest\tfield-27\t9007199254740993\n"
const parkingExclude = "3\t57.001\t11\t42\t57\t11\texclude\t-\tfield-27\t9007199254740993\n"

func stopsV2(rows string) string {
	return strings.Replace(stopData(rows), "stops-v1", "stops-v2", 1)
}

func TestParkingStops(t *testing.T) {
	ctx := t.Context()
	direct := strings.Replace(directStop, "service-direct\troadside\tfield-27", "parking-direct\tparking-or-rest\tfield-27\t9007199254740993", 1)
	for _, rows := range []string{parkingWalk, direct, parkingExclude} {
		path, digest := surveyFile(t, stopsV2(rows+"4"+walkStop[1:]))
		s, err := OpenStops(path, digest, surveyLoad)
		if err != nil {
			t.Fatal(err)
		}
		if m, err := s.Manoeuvre(ctx, reviewedSite().Stop); err != nil || m != planner.Roadside {
			t.Fatal(m, err)
		}
		site := reviewedSite()
		if rows != direct {
			site.Target.Latitude = 57.001
		}
		site.Stop.Feature = planner.StopFeature{Kind: planner.MappedParking, OSMType: "n", OSMID: 9007199254740993, Restriction: planner.NoRestrictionRecorded, SiteChecked: true}
		z := corridor.Zone{ID: 3, Latitude: site.Target.Latitude, Longitude: 11}
		check := func(candidate planner.GroundSite, allowed bool) {
			t.Helper()
			if excluded, err := s.Excluded(ctx, z, candidate.Stop); err != nil || excluded == allowed {
				t.Fatal(candidate, excluded, err)
			}
			m, err := s.Manoeuvre(ctx, candidate.Stop)
			if allowed && (err != nil || m != planner.ParkingOrRest) || !allowed && err == nil {
				t.Fatal(candidate, m, err)
			}
			g, err := s.CheckGround(ctx, candidate)
			if err != nil {
				t.Fatal(err)
			}
			if allowed && rows == direct {
				if g.Site != candidate || g.Geometry == nil || !g.CompleteProfile {
					t.Fatal(g)
				}
			} else if g != (planner.GroundEvidence{}) {
				t.Fatal(g)
			}
		}
		check(site, rows != parkingExclude)
		for _, change := range []func(*planner.StoppingPosition){
			func(p *planner.StoppingPosition) { p.Feature.SiteChecked = false },
			func(p *planner.StoppingPosition) { p.Feature.NamedByMarkedSite = true },
			func(p *planner.StoppingPosition) { p.Feature.Restriction = planner.RestrictionRecorded },
			func(p *planner.StoppingPosition) { p.Feature.OSMID-- },
			func(p *planner.StoppingPosition) { p.Feature.OSMType = "w" },
			func(p *planner.StoppingPosition) { p.DrivingWayID++ },
			func(p *planner.StoppingPosition) { p.At.Longitude += 0.0000001 },
		} {
			bad := site
			change(&bad.Stop)
			check(bad, false)
		}
	}
}

func TestParkingStopFormat(t *testing.T) {
	for _, data := range []string{
		stopData(parkingWalk), stopData(parkingExclude), stopsV2(parkingWalk + parkingExclude),
		stopsV2(strings.Replace(walkStop, "service-walk", "parking-walk", 1)),
		stopsV2(strings.Replace(parkingWalk, "parking-walk", "service-walk", 1)),
		stopsV2(strings.Replace(parkingWalk, "parking-walk", "parking-direct", 1)),
		stopsV2(strings.Replace(parkingWalk, "parking-or-rest", "-", 1)),
		stopsV2(parkingWalk + strings.Replace("4"+parkingExclude[1:], "\t57\t", "\t58\t", 1)),
	} {
		path, digest := surveyFile(t, data)
		if s, err := OpenStops(path, digest, surveyLoad); err == nil || s != nil {
			t.Errorf("accepted %q", data)
		}
	}
	for _, id := range []string{"", "0", "01", "-1", "1.0", "9223372036854775808", "1\t2"} {
		path, digest := surveyFile(t, stopsV2(strings.Replace(parkingWalk, "9007199254740993", id, 1)))
		if s, err := OpenStops(path, digest, surveyLoad); err == nil || s != nil {
			t.Errorf("accepted node %q", id)
		}
	}
}

func TestParkingNodeIsNeverTheDrivingWayEvidence(t *testing.T) {
	path, digest := surveyFile(t, stopsV2(strings.Replace(parkingWalk, "9007199254740993", "42", 1)))
	s, err := OpenStops(path, digest, surveyLoad)
	if err != nil {
		t.Fatal(err)
	}
	pos := reviewedSite().Stop
	pos.DrivingWayID = 0
	pos.Feature = planner.StopFeature{Kind: planner.MappedParking, OSMType: "n", OSMID: 42, Restriction: planner.NoRestrictionRecorded, SiteChecked: true}
	if excluded, err := s.Excluded(t.Context(), corridor.Zone{ID: 3, Latitude: 57.001, Longitude: 11}, pos); err != nil || !excluded {
		t.Fatal(excluded, err)
	}
}
