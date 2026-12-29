package elevation

import (
	"strconv"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const clearanceSiteRow = "site\t3\t57.001\t11\t9007199254740993\t57\t11\tparking\tn\t9007199254740995\tnone\tyes\n"
const clearanceOut = "out\tfield-A\tyes\tyes\tclear\tclear\t1\n42\t57\t11\t57.001\t11\tstone\n"
const clearanceBack = "back\tfield-B\tyes\tyes\tclear\tclear\t1\n42\t57.001\t11\t57\t11\tstone\n"

func clearanceData() string {
	return "terrain-clearance-v1\t8\t" + surveyLoad.SHA256 + "\n" + clearanceSiteRow + clearanceOut + clearanceBack
}

func TestOpenClearance(t *testing.T) {
	p, h := surveyFile(t, surveyData())
	grades, err := OpenSurvey(p, h, surveyLoad)
	if err != nil {
		t.Fatal(err)
	}
	a, b := planner.Point{Latitude: 57, Longitude: 11}, planner.Point{Latitude: 57.001, Longitude: 11}
	site := planner.GroundSite{
		Load: surveyLoad, ZoneID: 3, Target: b,
		Stop: planner.StoppingPosition{
			At: a, DrivingWayID: 9007199254740993,
			Feature: planner.StopFeature{Kind: planner.MappedParking, OSMType: "n", OSMID: 9007199254740995, Restriction: planner.NoRestrictionRecorded, SiteChecked: true},
		},
	}
	spans := []planner.WalkSpan{{WayID: 42, From: a, To: b}}
	for _, tc := range []struct {
		name, data        string
		complete, blocked bool
	}{
		{"complete", clearanceData(), true, false},
		{"partial", strings.Replace(clearanceData(), clearanceOut, "out\tunknown\n", 1), false, false},
		{"return exclusion", strings.Replace(strings.Replace(clearanceData(), clearanceOut, "out\tunknown\n", 1), "clear\tclear", "separated\tblocked", 1), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, digest := surveyFile(t, tc.data)
			tr, err := OpenClearance(path, digest, surveyLoad, grades)
			if err != nil {
				t.Fatal(err)
			}
			got, err := tr.CheckWalkTerrain(t.Context(), site, spans)
			if err != nil || got.CompleteProfile != tc.complete || (got.Barriers == planner.BarrierBetween) != tc.blocked || (got.Structures == planner.LevelsSeparated) != tc.blocked || got.KnownSurface != tc.complete {
				t.Fatal(got, err)
			}
			approaches, err := tr.MappedApproaches(t.Context(), site)
			if err != nil || tc.complete && (len(approaches) != 1 || approaches[0].Site != site) {
				t.Fatal(approaches, err)
			}
			for _, change := range []func(*planner.StoppingPosition){
				func(p *planner.StoppingPosition) { p.Feature.OSMID-- },
				func(p *planner.StoppingPosition) { p.Feature.SiteChecked = false },
				func(p *planner.StoppingPosition) { p.Feature.NamedByMarkedSite = true },
				func(p *planner.StoppingPosition) { p.DrivingWayID-- },
			} {
				other := site
				change(&other.Stop)
				if got, err := tr.CheckWalkTerrain(t.Context(), other, spans); err != nil || got.Drivable || got.Barriers != 0 {
					t.Fatal(got, err)
				}
				if got, err := tr.MappedApproaches(t.Context(), other); err != nil || len(got) != 0 {
					t.Fatal(got, err)
				}
			}
		})
	}
}

func TestOpenClearanceRecordLimit(t *testing.T) {
	var data strings.Builder
	data.WriteString("terrain-clearance-v1\t8\t" + surveyLoad.SHA256 + "\n")
	for i := 1; i <= 1025; i++ {
		data.WriteString(strings.Replace(clearanceSiteRow, "site\t3", "site\t"+strconv.Itoa(i), 1))
		data.WriteString(clearanceOut + clearanceBack)
		if i < 1024 {
			continue
		}
		p, h := surveyFile(t, data.String())
		got, err := OpenClearance(p, h, surveyLoad, nil)
		if i == 1024 && (err != nil || len(got.paths) != i) || i == 1025 && (err == nil || got != nil) {
			t.Fatalf("%d records: %v", i, err)
		}
	}
}

func TestOpenClearanceRejectsInvalidFiles(t *testing.T) {
	data := clearanceData()
	body := clearanceSiteRow + clearanceOut + clearanceBack
	change := func(old, new string) string { return strings.Replace(data, old, new, 1) }
	for name, bad := range map[string]string{
		"empty": "", "header only": change(body, ""), "wrong version": change("v1", "v2"),
		"stale ID": change("\t8\t", "\t9\t"), "stale extract": change(surveyLoad.SHA256, strings.Repeat("b", 64)),
		"blank": data + "\n", "CRLF": strings.ReplaceAll(data, "\n", "\r\n"), "extra field": change("stone", "stone\t"),
		"large": data + strings.Repeat("x", 4<<20), "long line": data + strings.Repeat("x", 1025),
		"zone overflow": change("site\t3", "site\t2147483648"), "feature overflow": change("9007199254740995", "9223372036854775808"),
		"leading zero": change("42\t", "042\t"), "decimal ID": change("42\t", "42.0\t"),
		"rounded": change("57.001", "57.0010000000000001"), "nonfinite": change("57.001", "NaN"),
		"coordinate": change("57.001", "91"), "kind": change("parking", "road"), "type": change("parking\tn", "parking\tx"),
		"service identity": change("parking", "service-road"), "restriction": change("none", "no"),
		"flag": change("yes", "true"), "structures": change("clear", "free"), "barriers": change("clear\tclear", "clear\topen"),
		"source": change("field-A", " "), "missing return": change(clearanceBack, ""),
		"both missing":    change(clearanceOut+clearanceBack, "out\tunknown\nback\tunknown\n"),
		"reversed labels": change("out\t", "back\t"), "truncated": change("clear\t1", "clear\t2"),
		"wrong way": change("42\t", "43\t"), "wrong endpoint": change("57.001", "57.002"),
		"surface": change("stone", "sand"), "mixed": change("stone", "mixed"),
		"duplicate": data + body, "other zone conflicting material": data + strings.NewReplacer("site\t3", "site\t4", "stone", "wood").Replace(body),
		"changed restriction": data + strings.Replace(body, "none", "recorded", 1),
		"target conflict":     data + strings.ReplaceAll(body, "57.001", "57.002"),
	} {
		t.Run(name, func(t *testing.T) {
			p, h := surveyFile(t, bad)
			if got, err := OpenClearance(p, h, surveyLoad, nil); err == nil || got != nil {
				t.Fatalf("accepted %s", name)
			}
		})
	}
	path, h := surveyFile(t, data)
	_, other := surveyFile(t, strings.TrimSuffix(data, "\n"))
	for _, pin := range []string{"", other, strings.ToUpper(h)} {
		if got, err := OpenClearance(path, pin, surveyLoad, nil); err == nil || got != nil {
			t.Fatal("accepted incorrect pin")
		}
	}
	if got, err := OpenClearance(path, h, surveyLoad, &Survey{}); err == nil || got != nil {
		t.Fatal("accepted stale grades")
	}
}

func TestOpenClearanceOrderedSteps(t *testing.T) {
	out := "out\tA\tyes\tyes\tclear\tclear\t2\n42\t57\t11\t57.0005\t11\tstone\n43\t57.0005\t11\t57.001\t11\twood\n"
	back := "back\tB\tyes\tyes\tunknown\tblocked\t2\n43\t57.001\t11\t57.0005\t11\twood\n42\t57.0005\t11\t57\t11\tunknown\n"
	data := strings.Replace(clearanceData(), clearanceOut+clearanceBack, out+back, 1)
	path, h := surveyFile(t, data+strings.Replace(clearanceSiteRow, "site\t3", "site\t4", 1)+out+back)
	tr, err := OpenClearance(path, h, surveyLoad, nil)
	if err != nil || len(tr.paths) != 2 {
		t.Fatal(err)
	}
	for site, records := range tr.paths {
		if records[0].Outbound.Source != "A" || records[0].Return.Source != "B" {
			t.Fatal("lost provenance")
		}
		approaches, err := tr.MappedApproaches(t.Context(), site)
		if err != nil || len(approaches) != 1 {
			t.Fatal(approaches, err)
		}
		a := approaches[0]
		if len(a.Outbound) != 2 || len(a.Return) != 2 || a.Outbound[0].WayID != 42 || a.Return[0].WayID != 43 || a.Return[0].To.Latitude != 57.0005 {
			t.Fatal(a)
		}
		got, err := tr.CheckWalkTerrain(t.Context(), site, a.Outbound)
		if err != nil || got.CompleteProfile || got.KnownSurface || got.Structures != 0 || got.Barriers != planner.BarrierBetween {
			t.Fatal(got, err)
		}
	}
}
