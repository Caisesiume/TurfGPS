package elevation

import (
	"math"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const measured = "measured-m\t2.5\tsurvey-A\n"
const positive = "borderline\t4\t0.1\t2.5\tsurvey-A\tvisit-B\n"

func stopsV3(rows string) string {
	return strings.Replace(stopData(rows), "stops-v1", "stops-v3", 1)
}

func TestStopsCoordinates(t *testing.T) {
	site := reviewedSite()
	parking := site
	parking.Stop.Feature = planner.StopFeature{Kind: planner.MappedParking, OSMType: "n", OSMID: 9007199254740993, Restriction: planner.NoRestrictionRecorded, SiteChecked: true}
	rows := strings.Replace(parkingWalk, "57.001", "57.00001", 1) + directStop + measured + positive
	path, digest := surveyFile(t, stopsV3(rows))
	s, err := OpenStops(path, digest, surveyLoad)
	if err != nil {
		t.Fatal(err)
	}
	m := planner.CoordinateMeasurement{Snapshot: digest, ZoneID: 3, Target: site.Target, Metres: 2.5, Source: "survey-A"}
	if s.Snapshot() != digest || s.Measurement(site) != m || s.Measurement(parking) != m {
		t.Fatal("missing publication or shared measurement")
	}
	screen := planner.CoordinateScreen{Site: site, Vertex: 4, DirectMetres: math.Nextafter(0.1, 0), Measurement: m}
	if got := s.CoordinateReview(screen); got.Screen != screen || got.Source != "visit-B" {
		t.Fatalf("missing recorded review %+v", got)
	}
	// A later parking block can independently attest the same measurement.
	path, pin := surveyFile(t, stopsV3(directStop+measured+positive+strings.Replace(parkingWalk, "57.001", "57.00001", 1)+"borderline\t0\t0\t2.5\tsurvey-A\tvisit-C\n"))
	both, err := OpenStops(path, pin, surveyLoad)
	if err != nil {
		t.Fatal(err)
	}
	parkScreen := planner.CoordinateScreen{Site: parking, Measurement: both.Measurement(parking)}
	if got := both.CoordinateReview(parkScreen); got.Source != "visit-C" || got.Screen != parkScreen {
		t.Fatalf("missing parking review %+v", got)
	}
	for _, change := range []func(*planner.CoordinateScreen){
		func(c *planner.CoordinateScreen) { c.Site = parking },
		func(c *planner.CoordinateScreen) { c.Site.Load.ID++ },
		func(c *planner.CoordinateScreen) { c.Site.Target.Latitude++ },
		func(c *planner.CoordinateScreen) { c.Site.Stop.DrivingWayID++ },
		func(c *planner.CoordinateScreen) { c.Vertex++ },
		func(c *planner.CoordinateScreen) { c.DirectMetres = 0.1 },
		func(c *planner.CoordinateScreen) { c.Measurement.Metres++ },
		func(c *planner.CoordinateScreen) { c.Measurement.Source += "x" },
		func(c *planner.CoordinateScreen) { c.Measurement.Snapshot += "x" },
	} {
		other := screen
		change(&other)
		if s.CoordinateReview(other) != (planner.CoordinateReview{}) {
			t.Fatalf("transferred review %+v", other)
		}
	}
	for _, data := range []string{stopData(directStop), stopsV2(directStop), stopsV3(directStop), stopsV3(directStop + measured), stopsV3(directStop + measured + positive + "4" + walkStop[1:])} {
		path, pin := surveyFile(t, data)
		other, err := OpenStops(path, pin, surveyLoad)
		if err != nil {
			t.Fatal(err)
		}
		if other.CoordinateReview(screen) != (planner.CoordinateReview{}) {
			t.Fatal("accepted previous snapshot")
		}
		current := screen
		current.Measurement.Snapshot = pin
		if !strings.Contains(data, "borderline") && other.CoordinateReview(current) != (planner.CoordinateReview{}) {
			t.Fatal("implicit review")
		}
		if !strings.Contains(data, "measured-m") && other.Measurement(site) != (planner.CoordinateMeasurement{}) {
			t.Fatal("implicit measurement")
		}
	}
}

func TestStopsCoordinateFailures(t *testing.T) {
	at := func(point string) string {
		return strings.Replace(walkStop, "\t57\t11\t", "\t"+point+"\t", 1)
	}
	for _, data := range []string{
		stopsV3(at("57\t180") + measured + positive + at("57\t-180") + positive),
		stopsV3(at("90\t10") + measured + positive + at("90\t11") + positive),
		stopsV3(walkStop + measured + strings.Replace(parkingWalk, "57.001", "57.002", 1) + positive),
		stopsV3(walkStop + strings.Replace(measured, "survey-A", "-", 1)),
		stopsV3(walkStop + measured + strings.Replace(positive, "visit-B", "-", 1)),
		stopsV3(walkStop + measured + strings.Replace(positive, "survey-A", "survey-B", 1)),
		stopsV3(walkStop + measured + strings.Replace(positive, "2.5", "2.6", 1)),
		stopsV3(walkStop + measured + strings.TrimSpace(positive) + "\textra\n"),
		stopsV3(walkStop + measured + "borderline\t4\n"),
		stopData(walkStop + measured), stopsV2(walkStop + measured), stopsV3(parkingExclude + measured),
		stopsV3(walkStop + positive), stopsV3(walkStop + measured + parkingWalk + measured),
		stopsV3(walkStop + measured + positive + positive), stopsV3(walkStop + measured + "4" + walkStop[1:] + positive),
		stopsV3(walkStop + "historical-m\t2.5\tsurvey-A\n"),
	} {
		rejectCoordinates(t, data)
	}
	for _, bad := range []string{"0", "-1", "NaN", "+Inf", "1e2", "2.50", ""} {
		rejectCoordinates(t, stopsV3(walkStop+strings.Replace(measured, "2.5", bad, 1)))
	}
	for _, bad := range []string{"-1\t0.1", "04\t0.1", "4\tNaN", "4\t-1", "4\t999"} {
		rejectCoordinates(t, stopsV3(walkStop+measured+strings.Replace(positive, "4\t0.1", bad, 1)))
	}
	for _, bad := range []string{"visit-B", "survey-A", "2.5", "borderline"} {
		rejectCoordinates(t, stopsV3(walkStop+measured+strings.Replace(positive, bad, "", 1)))
	}
}

func rejectCoordinates(t *testing.T, data string) {
	t.Helper()
	path, pin := surveyFile(t, data)
	if s, err := OpenStops(path, pin, surveyLoad); err == nil || s != nil {
		t.Fatalf("accepted %q", data)
	}
}
