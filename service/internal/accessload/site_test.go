package accessload

import (
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// #303 uses separate constructed files. Each starts with two open ways
// ringing a square, its closed outline and three roads (one inside, two outside).
const (
	siteID303 int64 = synthetic + 3030
	way303          = synthetic + 30300
	node303         = synthetic + 303000
)

func siteCase(access string, ways ...int64) constructed {
	e := constructed{rels: []osmRelation{{
		id: siteID303, tags: map[string]string{"type": "site", "site": "parking", "access": access}, ways: ways,
	}}}
	for i, p := range [][2]float64{
		{0, 0}, {0, 4}, {4, 4}, {4, 0}, {1, 1}, {2, 2}, {5, 5}, {6, 6}, {7, 7},
	} {
		e.nodes = append(e.nodes, osmNode{id: node303 + int64(i), lat: 57 + p[0]/1000, lon: 11 + p[1]/1000})
	}
	for i, refs := range [][]int64{{0, 1, 2}, {2, 3, 0}, {0, 1, 2, 3, 0}, {4, 5}, {6, 7}, {7, 8}} {
		w := osmWay{id: way303 + int64(i), tags: map[string]string{"note": "synthetic, not from OpenStreetMap: TurfGPS #303 test case"}}
		if i >= 3 {
			w.tags["highway"] = "service"
		}
		for _, n := range refs {
			w.nodes = append(w.nodes, node303+n)
		}
		e.ways = append(e.ways, w)
	}
	return e
}

func readSite(t *testing.T, e constructed) *Extract {
	t.Helper()
	ex, logs, err := readLogged(e.write(t))
	if err != nil || len(logs) != 0 {
		t.Fatalf("read: %v, unexpected logs %v", err, logs)
	}
	return ex
}

func TestSiteRepeatedRelationTags(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ key, first, second string }{
		{"access", "private", "yes"},
		{"access", "yes", "private"},
		{"type", "site", "route"},
		{"type", "route", "site"},
		{"access", "private", "private"},
		{"type", "site", "site"},
	} {
		t.Run(tc.key+"/"+tc.first+"/"+tc.second, func(t *testing.T) {
			e := siteCase("private")
			e.nodes[4].tags = map[string]string{"amenity": "parking", "access": "yes"}
			e.ways[3].tags["maxspeed"] = "30"
			r := &e.rels[0]
			r.nodes = []int64{e.nodes[4].id}
			r.tags[tc.key] = tc.first
			r.extraTags = [][2]string{{tc.key, tc.second}}

			var stops roadBatch
			ex, err := readFile(e.write(t), nil, stops.rememberParking, stops.add)
			if tc.first != tc.second {
				if err == nil || !strings.Contains(err.Error(), "conflicting tags") || ex != nil || len(stops.parking) != 0 {
					t.Fatalf("want conflict before staging parking, got err=%v, parking=%v", err, stops.parking)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !siteMember303(t, ex, r.id, 'n', r.nodes[0]).Parking || len(stops.parking) != 1 {
				t.Fatal("identical repeat lost parking evidence")
			}
		})
	}
}

func TestSiteNoHull(t *testing.T) {
	t.Parallel()
	e := siteCase("customers", way303, way303+1)
	ex := readSite(t, e)
	for _, id := range e.rels[0].ways {
		holdMarked(t, "AC9", ex, id, "access", "customers")
	}
	if len(ex.Ways) != 2 || len(ex.Areas) != 0 {
		t.Errorf("want only the two ring segments, got %d ways and %d areas", len(ex.Ways), len(ex.Areas))
	}
}

func TestSitePerimeter(t *testing.T) {
	t.Parallel()
	for _, id := range []int64{way303 + 2, way303} {
		e := siteCase("private", way303+3, way303+4, way303+5, id)
		e.rels[0].perimeter = id
		for _, i := range []int{2, 3, 4} {
			e.ways[i].tags["access"] = "yes"
		}
		e.ways[5].tags["motorcar"] = "yes"
		ex := readSite(t, e)
		for _, w := range e.rels[0].ways {
			holdMarked(t, "AC17", ex, w, "access", "private")
		}
		if id == way303+2 && (len(ex.Areas) != 1 || ex.Areas[0].ID != id || ex.Areas[0].Values[3] == nil || *ex.Areas[0].Values[3] != "private") {
			t.Error("AC17: missing private perimeter area")
		}
	}
}

func siteMember303(t *testing.T, ex *Extract, site int64, typ byte, id int64) SiteMember {
	t.Helper()
	for _, m := range ex.SiteMembers {
		if m.SiteID == site && m.Type == typ && m.ID == id {
			return m
		}
	}
	t.Fatalf("missing site %d member %c%d", site, typ, id)
	return SiteMember{}
}

func TestSiteEligibility(t *testing.T) {
	t.Parallel()
	for _, tags := range []map[string]string{
		{"type": "site"}, {"type": "site", "access": "yes"}, {"type": "site", "access": "private", "motor_vehicle": "designated"},
		{"type": "site", "access": "public", "motorcar:forward": "allowed", "vehicle:backward": "permissive"},
		{"type": "route", "access": "private"},
	} {
		e := siteCase("", way303+2, way303+3)
		e.rels[0].tags = tags
		e.rels[0].perimeter = way303 + 2
		ex := readSite(t, e)
		if len(ex.Ways)+len(ex.Areas)+len(ex.Barriers)+len(ex.SiteMembers) != 0 {
			t.Errorf("AC3: %v contributed features", tags)
		}
	}
	for _, key := range Keys {
		e := siteCase("", way303+3)
		e.rels[0].tags = map[string]string{"type": "site", key: "customers"}
		holdMarked(t, key, readSite(t, e), way303+3, key, "customers")
	}
}

func TestSitePermissions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, siteKey string
		own, want     map[string]string
	}{
		{"same key", "access", map[string]string{"access": "yes"}, map[string]string{"access": "yes"}},
		{"more specific member", "access", map[string]string{"motorcar": "yes"}, map[string]string{"motorcar": "yes"}},
		{"more specific site", "motorcar", map[string]string{"access": "yes"}, map[string]string{"access": "yes", "motorcar": "private"}},
		{"directional permission", "access", map[string]string{"motorcar:forward": "yes", "motorcar:backward": "yes"}, map[string]string{"motorcar:forward": "yes", "motorcar:backward": "yes", "access": "private"}},
		{"own restriction", "motorcar", map[string]string{"access": "customers"}, map[string]string{"access": "customers"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := siteCase("", way303+3)
			e.rels[0].tags = map[string]string{"type": "site", tc.siteKey: "private"}
			for k, v := range tc.own {
				e.ways[3].tags[k] = v
			}
			ex := readSite(t, e)
			want, _ := valuesOf(tc.want)
			if len(ex.Ways) != 1 || ex.Ways[0].ID != way303+3 || !reflect.DeepEqual(ex.Ways[0].Values, want) {
				t.Errorf("AC11: want one way with effective keys %v", tc.want)
			}
			m := siteMember303(t, ex, siteID303, 'w', way303+3)
			own, _ := valuesOf(tc.own)
			if m.Perimeter || !m.Way || m.Area || !reflect.DeepEqual(m.Own, own) {
				t.Errorf("incorrect membership %+v", m)
			}
		})
	}
}

func TestSiteOverlaps(t *testing.T) {
	t.Parallel()
	for _, reverse := range []bool{false, true} {
		e := siteCase("private", way303+2, way303+2)
		e.ways[2].tags["access"] = "yes"
		e.rels = append(e.rels, osmRelation{id: siteID303 + 1, tags: map[string]string{"type": "site", "motorcar": "customers"}, ways: []int64{way303 + 2}})
		if reverse {
			e.rels[0].tags, e.rels[1].tags = e.rels[1].tags, e.rels[0].tags
		}
		ex := readSite(t, e)
		want, _ := valuesOf(map[string]string{"access": "yes", "motorcar": "customers"})
		if len(ex.SiteMembers) != 2 || len(ex.Ways) != 1 || len(ex.Areas) != 1 || !reflect.DeepEqual(ex.Ways[0].Values, want) || !reflect.DeepEqual(ex.Areas[0].Values, want) {
			t.Fatalf("reverse=%t: want two memberships, one restricted way and area", reverse)
		}
		for _, r := range e.rels {
			m := siteMember303(t, ex, r.id, 'w', way303+2)
			raw, _ := valuesOf(r.tags)
			if !reflect.DeepEqual(m.Site, raw) || !m.Way || !m.Area || !slices.Contains(ex.Areas[0].siteIDs, r.id) {
				t.Errorf("lost site %d evidence", r.id)
			}
		}
	}
}

func TestSiteRawKeys(t *testing.T) {
	t.Parallel()
	e := siteCase("", way303+3)
	var site, own Values
	for i, k := range Keys {
		s, w := "site-"+k, "own-"+k
		site[i], own[i] = &s, &w
		e.rels[0].tags[k], e.ways[3].tags[k] = s, w
	}
	ex := readSite(t, e)
	m := siteMember303(t, ex, siteID303, 'w', way303+3)
	if !reflect.DeepEqual(m.Site, site) || !reflect.DeepEqual(m.Own, own) || len(ex.Ways) != 1 || !reflect.DeepEqual(ex.Ways[0].Values, own) {
		t.Error("expected both raw vectors and the independently marked way's own keys")
	}
}

func TestSiteNodes(t *testing.T) {
	t.Parallel()
	for _, tags := range []map[string]string{nil, {"amenity": "parking"}, {"amenity": "parking", "access": "yes"}} {
		e := siteCase("private")
		e.nodes[4].tags = tags
		e.rels[0].nodes = []int64{node303 + 4}
		ex := readSite(t, e)
		if len(ex.Barriers)+len(ex.BarrierWays)+len(ex.Ways)+len(ex.Areas) != 0 {
			t.Errorf("AC3/18: %v produced routing evidence", tags)
		}
		if tags != nil {
			m := siteMember303(t, ex, siteID303, 'n', node303+4)
			own, _ := valuesOf(tags)
			if !m.Parking || m.Way || m.Area || !reflect.DeepEqual(m.Own, own) {
				t.Errorf("AC18: wrong parking evidence %+v", m)
			}
		}
	}
}

func TestSiteAreas(t *testing.T) {
	t.Parallel()
	for _, parking := range []bool{false, true} {
		for _, offset := range []int64{-1, 1} {
			e := siteCase("customers", way303+2)
			r := osmRelation{id: siteID303 + offset, tags: map[string]string{"type": "multipolygon"}, ways: []int64{way303, way303 + 1}}
			if parking {
				r.tags["amenity"] = "parking"
				e.ways[2].tags["amenity"] = "parking"
			}
			e.rels[0].relations = []int64{r.id}
			e.rels = append(e.rels, r)
			if offset < 0 {
				slices.Reverse(e.rels)
			}
			ex := readSite(t, e)
			if len(ex.Areas) != 2 || len(ex.Ways) != 1 || len(ex.SiteMembers) != 2 {
				t.Fatalf("AC6/19: wanted closed way and multipolygon, got %+v", ex)
			}
			for typ, id := range map[byte]int64{'w': way303 + 2, 'r': r.id} {
				m := siteMember303(t, ex, siteID303, typ, id)
				if !m.Area || m.Way != (typ == 'w') || m.Parking != parking {
					t.Errorf("wrong membership %+v", m)
				}
				i := slices.IndexFunc(ex.Areas, func(a Area) bool { return a.Type == typ && a.ID == id })
				if i < 0 || !reflect.DeepEqual(ex.Areas[i].Values, m.Site) || m.Site[3] == nil || *m.Site[3] != "customers" || !slices.Contains(ex.Areas[i].siteIDs, siteID303) {
					t.Errorf("missing customers area %c%d", typ, id)
				}
			}
		}
	}
	e := siteCase("customers", way303+2)
	e.ways[2].tags["amenity"] = "parking"
	e.ways[2].tags["access"] = "yes"
	ex := readSite(t, e)
	m := siteMember303(t, ex, siteID303, 'w', way303+2)
	if !m.Parking || !m.Area || len(ex.Areas) != 1 || ex.Areas[0].Values[3] == nil || *ex.Areas[0].Values[3] != "yes" {
		t.Error("AC19: reopened area must retain parking evidence")
	}
}

func TestSiteNonAreas(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"site", "route"} {
		e := siteCase("customers", way303+2)
		e.ways[2].tags["highway"] = "service"
		e.rels[0].relations = []int64{siteID303 + 1}
		e.rels = append(e.rels, osmRelation{id: siteID303 + 1, tags: map[string]string{"type": kind}, ways: []int64{way303 + 3}})
		ex := readSite(t, e)
		holdMarked(t, "AC7/13", ex, way303+2, "access", "customers")
		if len(ex.Ways) != 1 || len(ex.Areas) != 0 || len(ex.SiteMembers) != 1 {
			t.Errorf("AC7/13: expected only closed highway, nested %s", kind)
		}
	}
}

func readSiteSkip(t *testing.T, e constructed, typ string, id int64, reason SkipReason, bucket string) *Extract {
	t.Helper()
	ex, logs, err := readLogged(e.write(t))
	if err != nil || len(logs) != 1 {
		t.Fatalf("want successful read with one warning, got %v, %v", err, logs)
	}
	w := logs[0]
	if w.level != slog.LevelWarn || w.attrs["reason"].String() != string(reason) || w.attrs["osm_type"].String() != typ || w.attrs["osm_id"].Any() != id || w.attrs["site_id"].Any() != siteID303 {
		t.Errorf("want warning naming site %d, %s %d and %s, got %+v", siteID303, typ, id, reason, w)
	}
	counts := map[string]map[SkipReason]int64{"area": ex.Skipped, "way": ex.SkippedWays, "site": ex.SkippedSiteMembers}
	if counts[bucket][reason] != 1 || total(ex.Skipped)+total(ex.SkippedWays)+total(ex.SkippedSiteMembers) != 1 {
		t.Errorf("want only %s %s once, got %v", bucket, reason, counts)
	}
	if ex.WayFeatures != int64(len(ex.Ways)) || ex.AreaFeatures != int64(len(ex.Areas)) {
		t.Error("feature counts disagree with retained rows")
	}
	return ex
}

func TestSiteUnreadableMember(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, typ string
		id        int64
		reason    SkipReason
		bucket    string
	}{
		{"missing way", "way", way303 + 9, SkipMissingWay, "site"},
		{"missing node", "node", node303 + 9, SkipMissingNode, "site"},
		{"missing relation", "relation", siteID303 + 1, SkipMissingRelation, "site"},
		{"incomplete way", "way", way303 + 4, SkipMissingNode, "way"},
		{"unclosed relation", "relation", siteID303 + 1, SkipRingNotClosed, "area"},
		{"partial relation", "relation", siteID303 + 1, SkipMissingWay, "area"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			access := "customers"
			if tc.reason == SkipMissingRelation {
				access = "private"
			}
			e := siteCase(access, way303+3)
			switch tc.typ {
			case "node":
				e.rels[0].nodes = []int64{tc.id}
			case "way":
				e.rels[0].ways = append(e.rels[0].ways, tc.id)
				if tc.reason == SkipMissingNode {
					e.ways[4].nodes[1] = node303 + 9
				}
			case "relation":
				e.rels[0].relations = []int64{tc.id}
				if tc.reason != SkipMissingRelation {
					ways := []int64{way303}
					if tc.reason == SkipMissingWay {
						ways = []int64{way303 + 9, way303 + 2}
					}
					e.rels = append(e.rels, osmRelation{id: tc.id, tags: map[string]string{"type": "multipolygon"}, ways: ways})
				}
			}
			ex := readSiteSkip(t, e, tc.typ, tc.id, tc.reason, tc.bucket)
			holdMarked(t, "AC20/23", ex, way303+3, "access", access)
			if len(ex.Ways) != 1 || !siteMember303(t, ex, siteID303, 'w', way303+3).Way {
				t.Error("expected one readable sibling way")
			}
			if len(ex.Areas) != 0 || len(ex.SiteMembers) != 1 {
				t.Error("unreadable member survived")
			}
		})
	}
}

func TestSitePartialAreaRequiresOwnKey(t *testing.T) {
	t.Parallel()
	const id = siteID303 + 1
	for _, tc := range []struct {
		name, key, value string
		wantAccess       string
	}{
		{"parking alone", "amenity", "parking", ""},
		{"own restriction", "access", "private", "private"},
		{"site still restricts", "access:backward", "yes", "customers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := siteCase("customers", way303+3)
			e.rels[0].relations = []int64{id}
			tags := map[string]string{"type": "multipolygon", tc.key: tc.value}
			e.rels = append(e.rels, osmRelation{id: id, tags: tags, ways: []int64{way303 + 9, way303 + 2}})
			ex := readSiteSkip(t, e, "relation", id, SkipMissingWay, "area")
			holdMarked(t, "AC20", ex, way303+3, "access", "customers")
			if tc.wantAccess == "" {
				if len(ex.Areas) != 0 || len(ex.SiteMembers) != 1 {
					t.Error("site supplied partial rings without a relation access key")
				}
				return
			}
			m := siteMember303(t, ex, siteID303, 'r', id)
			own, _ := valuesOf(tags)
			if len(ex.SiteMembers) != 2 || len(ex.Areas) != 1 || !m.Area || !reflect.DeepEqual(m.Own, own) || m.Site[3] == nil || *m.Site[3] != "customers" {
				t.Fatal("missing retained area membership or raw keys")
			}
			a := ex.Areas[0]
			own[3] = &tc.wantAccess
			if !a.partial || a.Type != 'r' || a.ID != id || len(a.Lines) != 1 || a.Lines[0].Way != way303+2 || !slices.Contains(a.siteIDs, siteID303) || !reflect.DeepEqual(a.Values, own) {
				t.Errorf("wrong retained ring %+v", a)
			}
		})
	}
}

func TestSiteDegenerateAreaKeepsWay(t *testing.T) {
	t.Parallel()
	for _, outline := range []bool{false, true} {
		e := siteCase("customers", way303+2)
		e.ways[2].nodes = []int64{node303, node303 + 1, node303}
		if outline {
			e.rels[0].tags["access"] = "private"
			e.rels[0].perimeter = way303 + 2
			e.rels[0].ways = append(e.rels[0].ways, way303+3)
			e.ways[3].tags["access"] = "yes"
		}
		ex := readSiteSkip(t, e, "way", way303+2, SkipDegenerateRing, "area")
		if len(ex.Areas) != 0 || len(ex.Ways) != len(e.rels[0].ways) {
			t.Fatal("AC21/22: want all ways but no area")
		}
		for _, id := range e.rels[0].ways {
			holdMarked(t, "AC21/22", ex, id, "access", e.rels[0].tags["access"])
			m := siteMember303(t, ex, siteID303, 'w', id)
			if !m.Way || m.Area || m.Perimeter != outline {
				t.Errorf("wrong surviving membership %+v", m)
			}
		}
	}
}

// A directional restriction qualifies the site, but merging its motorcar=yes
// into an already private way would erase the way's plain restriction.
func TestSiteKeepsIndependentRestrictions(t *testing.T) {
	t.Parallel()
	e := siteCase("customers", way303+3, way303+4)
	e.rels[0].tags["motorcar"] = "yes"
	e.rels[0].tags["access:forward"] = "no"
	e.rels[0].nodes = []int64{node303 + 4}
	e.nodes[4].tags = map[string]string{"amenity": "parking", "access": "private"}
	e.ways[3].tags["access"] = "private"
	ex := readSite(t, e)
	own, _ := valuesOf(e.ways[3].tags)
	if len(ex.Barriers) != 1 || ex.Barriers[0].ID != node303+4 || !reflect.DeepEqual(ex.Barriers[0].Values, own) {
		t.Error("lost independently restricted node")
	}
	holdMarked(t, "keyless aisle", ex, way303+4, "access:forward", "no")
	i := slices.IndexFunc(ex.Ways, func(w Way) bool { return w.ID == way303+3 })
	if i < 0 || !reflect.DeepEqual(ex.Ways[i].Values, own) {
		t.Error("site masked the way's own plain restriction")
	}
}
