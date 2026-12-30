// Package accessload fills the access-marking tables of `Architecture.md § The
// access-marking tables` from the `.osm.pbf` file the routing tiles are built
// from (#255, `§ Loading from the extract the tiles are built from`).
//
// The tables generate the marking. For marked sites the reader selects an
// effective vector and preserves both original vectors for SQL verification.
//
// A FEATURE LOST ON LOAD FAILS THE LOAD. The reader counts every feature it
// takes as it reads it, and the writer records that count beside the rows each
// table received; the load record's CHECK refuses a row where the two differ.
// A failed load writes nothing: the previous load stays current, or none is.
// A feature the file does not hold whole is the exception (ADR-0009, the
// Owner's decisions on PR #306): an area the reader cannot take whole, an area
// read whole that PostGIS draws nothing from (write.go), and a way whose
// geometry cannot be built are each skipped with one warning and counted
// apart by reason. A skipped relation can also contribute one retained area
// (FR-146), subject to the same row check. A feature is skipped only for one
// of the reasons skippable names; any other reason it cannot be read for
// fails the load (the lead's ruling B1 on PR #306). And a load that skipped
// more features than its predecessor by more than a configured margin is not
// made current (write.go, the mass-skip guard).
//
// A WAY WHOSE GEOMETRY CANNOT BE BUILT — one naming a node the file does not
// hold, or one of fewer than two nodes — is not stored in access_way, whose
// geometry is required. The routing engine builds no edge from such a way
// either (Valhalla 3.9.1 drops a way of fewer than two nodes,
// `src/mjolnir/pbfgraphparser.cc` lines 2361–2365, and builds no edge from a
// way any of whose nodes has no coordinate, `src/mjolnir/graphbuilder.cc`
// lines 241–255), so no leg built on tiles from the same file runs along it
// and the route check, which reads a way's marking by the way ids of a leg's
// edges, has no id of it to read. A barrier node on it keeps its row and its
// pair with the way, by their ids. Its marking is lost where the route check
// reads by position: a gap's segment near it (`Architecture.md § The route
// check`, step 5) and the run's network, which then reads a highway way among
// the skipped ones as unmarked and ends a run sooner, a smaller least run.
//
// IT IS NEVER ON A REQUEST PATH. `cmd/accessload` runs it; nothing the request
// surface imports reaches it.
//
// THE AREA FEATURES (`access_area`, #253, `FR-128`) are the set `Architecture.md
// § What the tables hold` names: every closed way without a `highway` key, every
// closed way tagged `area=yes`, every closed way carrying an area-only
// highway value or another area-only tag (RD-088), and
// every relation of a type OpenStreetMap draws as an area (areaRelationTypes),
// carrying access keys directly or through a site, plus closed perimeter
// ways of marked sites. The reader takes each one's linework — the
// closed way, or every way the relation names as a member, whatever its role —
// and PostGIS draws the area from it as the rows enter the table (write.go).
//
// AN AREA THIS READER CANNOT TAKE WHOLE IS SKIPPED WITH A WARNING, AND THE LOAD
// CONTINUES (ADR-0009, the Owner's decision on PR #306): a member way or node
// the file does not hold, a relation naming a relation or no way, linework
// whose ends do not close into rings, or a closed way with too few nodes to
// enclose anything. A marked relation keeps its closing rings (FR-146).
// Every marked way keeps its own values in access_way. Each skipped
// area is logged once, as a warning naming it and the reason and no
// coordinate, and counted by reason in Extract.Skipped. Node members are not
// linework and are passed over: they enclose nothing under any reading.
//
// SO IS AN OLD-STYLE AREA RELATION (#301, `RD-087`, `RD-093`, ADR-0009). In
// the older tagging an area relation carries no key that defines a feature
// and the feature's tags sit on its ring's ways. Where those are ways this
// reader takes neither as areas nor as roads, the marking is read as a way's
// and the area the relation draws as no area at all, so the unmarked ways
// inside it route as public road. The reader warns of each such relation
// (oldStyleTags): one with a marked member way that is neither an area nor a
// road, one naming a way the file does not hold, as one clipped at the
// extract's edge may, and one naming a relation, whose ways are not checked.
// A member carrying `highway` keeps its marking as a road's and makes no
// warning (the Owner's decision on PR #306).
package accessload

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// Keys are the twelve access keys of `§ What the tables hold`, in the order of
// the tables' columns. A `:conditional` form of any of them is not among them:
// the Owner's third tag decision on #258 is that the loader reads none.
var Keys = [12]string{
	"motorcar", "motor_vehicle", "vehicle", "access",
	"motorcar:forward", "motor_vehicle:forward", "vehicle:forward", "access:forward",
	"motorcar:backward", "motor_vehicle:backward", "vehicle:backward", "access:backward",
}

// Values are a feature's values for the twelve keys, nil where it does not
// carry one.
type Values [12]*string

// valuesOf returns tags' values for the twelve keys, and whether it carries
// any.
func valuesOf(tags map[string]string) (Values, bool) {
	var (
		v        Values
		carrying bool
	)

	for i, k := range Keys {
		if val, ok := tags[k]; ok {
			v[i] = &val
			carrying = true
		}
	}

	return v, carrying
}

// Way is a row of access_way.
type Way struct {
	ID     int64
	Values Values
	Nodes  []int64

	// Lons and Lats are the way's nodes' coordinates, in node order.
	Lons, Lats []float64
}

// Barrier is a row of access_barrier.
type Barrier struct {
	ID      int64
	Barrier *string
	Values  Values
	Lon     float64
	Lat     float64
}

// Pair is a way and one of its nodes.
type Pair struct{ Way, Node int64 }

// Area is a row of access_area, before PostGIS draws it: the feature, its
// values, and its linework.
type Area struct {
	// Type is 'w' for a closed way and 'r' for a relation, as
	// access_area.osm_type spells them.
	Type byte
	ID   int64

	Values Values

	// Kind is a relation's type, and empty for a closed way: the warning
	// naming an area the writer skips carries it.
	Kind string

	// Lines is the area's linework: the closed way itself, or each way the
	// relation contributes, in member order.
	Lines []Line

	// partial means the reader already warned and counted this relation.
	partial bool
	siteIDs []int64

	// FR-141 notice evidence only. An empty outline cannot prove coverage.
	parkingRestricted bool
	parkingWKT        string
}

// Line is one way of an area's linework, its coordinates in node order.
type Line struct {
	Way        int64
	Lons, Lats []float64
}

// Extract is everything the loader takes from one file.
type Extract struct {
	// SHA256 is the file's SHA-256, in lower-case hex.
	SHA256 string

	// Timestamp is the file's own timestamp, where its header carries one.
	Timestamp time.Time

	Ways     []Way
	Barriers []Barrier

	// BarrierWays pairs each barrier with every way referencing it.
	BarrierWays []Pair

	// Junctions pairs each `highway` way with each of its nodes that a way in
	// Ways also has, so the writer can find where an unmarked way meets a
	// marked one without computing the marking here.
	Junctions []Pair

	// Areas include features marked through a site.
	Areas []Area

	// Independent outlines for #300. These do not establish access or a stop.
	parkingAreas []parkingArea

	// WayFeatures, BarrierFeatures and AreaFeatures are the counts of
	// features carrying keys directly or through a site, counted as they were
	// read; WayFeatures counts only the ways whose geometry was built, and
	// AreaFeatures the areas sent for drawing, including retained rings.
	WayFeatures, BarrierFeatures, AreaFeatures int64

	// Skipped counts, by reason, the areas the reader could not take whole
	// and skipped, each logged once as a warning (ADR-0009).
	Skipped map[SkipReason]int64

	// SkippedWays counts, by reason, the ways carrying a key whose geometry
	// could not be built, each skipped and logged once as a warning
	// (ADR-0009).
	SkippedWays map[SkipReason]int64

	SiteMembers []SiteMember
	// Only missing members. Geometry skips are already in Skipped or SkippedWays.
	SkippedSiteMembers map[SkipReason]int64
}

// SkipReason is why an area was skipped: the operator's count and the
// warning's `reason` both name it.
type SkipReason string

// The reasons a feature is skipped (ADR-0009). They are the whole list:
// skippable names each, and a feature that cannot be read for any other reason
// fails the load (the lead's ruling B1 on PR #306).
const (
	// SkipOldStyleMarkedMember: an old-style area relation names a way
	// carrying a key that is neither an area nor a road.
	SkipOldStyleMarkedMember SkipReason = "old_style_marked_member"

	// SkipRelationMember: an area relation names a relation as a member.
	SkipRelationMember SkipReason = "relation_member"

	// SkipMissingWay: an area relation names a way the file does not hold.
	SkipMissingWay SkipReason = "missing_way"

	SkipMissingRelation SkipReason = "missing_relation"

	// SkipMissingNode: a member way of an area relation names a node the
	// file does not hold.
	SkipMissingNode SkipReason = "missing_node"

	// SkipNoWay: an area relation carrying a key names no way.
	SkipNoWay SkipReason = "no_way"

	// SkipRingNotClosed: an area relation's member ways do not close into
	// rings.
	SkipRingNotClosed SkipReason = "ring_not_closed"

	// SkipDegenerateRing: a closed way, or a member way, has too few nodes
	// to enclose anything.
	SkipDegenerateRing SkipReason = "degenerate_ring"

	// SkipNotDrawn: an area read whole whose linework PostGIS draws no area
	// from (write.go).
	SkipNotDrawn SkipReason = "not_drawn"

	// SkipTooFewNodes: a way carrying a key has fewer than two nodes, so no
	// line can be built from it. A way naming a node the file does not hold
	// is skipped as SkipMissingNode.
	SkipTooFewNodes SkipReason = "too_few_nodes"
)

// The warnings a skip logs, one for each table a feature is skipped from.
const (
	areaSkipped = "an area the loader cannot read whole is skipped and not stored; the ways carrying a key keep their own markings (ADR-0009)"
	waySkipped  = "a way whose geometry cannot be built is skipped and not stored; the routing engine builds no edge from it, and its barriers keep their own markings (ADR-0009)"
)

// skippable reports whether reason is one a feature may be skipped for: the
// reasons of ADR-0009, each named here. Any other reason a feature cannot be
// read whole fails the load, as every such feature did before ADR-0009 (the
// lead's ruling B1 on PR #306), so a reason added to the reader is a failure
// until it is added here, which is a change to a safety rule.
func skippable(reason SkipReason) bool {
	switch reason {
	case SkipOldStyleMarkedMember, SkipRelationMember, SkipMissingWay, SkipMissingNode, SkipMissingRelation, SkipNoWay,
		SkipRingNotClosed, SkipDegenerateRing, SkipNotDrawn, SkipTooFewNodes:
		return true
	default:
		return false
	}
}

// skipper logs and counts the features skipped from one table, each once,
// whatever number of reasons it has: the first found is the one named.
type skipper struct {
	log     *slog.Logger
	msg     string
	seen    map[skipped]bool
	counts  map[SkipReason]int64
	siteIDs map[skipped][]int64
}

// skipped is an area by its access_area key.
type skipped struct {
	typ byte
	id  int64
}

func newSkipper(log *slog.Logger, msg string) *skipper {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	return &skipper{log: log, msg: msg, seen: map[skipped]bool{}, counts: map[SkipReason]int64{}, siteIDs: map[skipped][]int64{}}
}

// skip records that the feature typ/id cannot be taken whole, for reason, naming the
// member or node it concerns; a second call for the same feature does nothing.
// The warning carries ids and no coordinate. A reason skippable does not name
// skips nothing, logs nothing and is returned as the error that fails the load.
func (s *skipper) skip(typ byte, id int64, kind string, reason SkipReason, member int64, detail string) error {
	if !skippable(reason) {
		return fmt.Errorf("%s, and %q is not a reason the loader skips a feature for (ADR-0009)", detail, reason)
	}

	k := skipped{typ, id}
	if s.seen[k] {
		return nil
	}

	s.seen[k] = true
	s.counts[reason]++

	osmType := "relation"
	switch typ {
	case 'w':
		osmType = "way"
	case 'n':
		osmType = "node"
	}

	attrs := []any{"osm_type", osmType, "osm_id", id, "type", kind, "reason", string(reason), "member", member}
	if ids := s.siteIDs[k]; len(ids) != 0 {
		attrs = append(attrs, "site_id", ids[0], "site_ids", ids)
		detail = fmt.Sprintf("site %v member %s %d: %s", ids, osmType, id, detail)
	}
	s.log.Warn(s.msg, append(attrs, "detail", detail)...)

	return nil
}

// unreadable is why a feature's geometry cannot be built: its reason and the
// member or node it concerns.
type unreadable struct {
	reason SkipReason
	member int64
	msg    string
}

func (u *unreadable) Error() string { return u.msg }

func cannotDraw(reason SkipReason, member int64, format string, args ...any) error {
	return &unreadable{reason: reason, member: member, msg: fmt.Sprintf(format, args...)}
}

// ReadFile logs each skipped form and counts it even with a nil logger.
// Sites identify member relations, area relations identify member ways,
// and ways determine which node coordinates to keep. All four passes
// must hash to the same SHA-256.
func ReadFile(path string, log *slog.Logger) (*Extract, error) {
	return readFile(path, log, nil, nil)
}

func readFile(path string, log *slog.Logger, stageNode func(osmpbf.Node) error, stageRoad func(osmpbf.Way) error) (*Extract, error) {
	skips := newSkipper(log, areaSkipped)
	waySkips := newSkipper(log, waySkipped)
	missing := newSkipper(log, "a marked site's missing member is skipped (FR-144)")
	sites := &sitesPass{features: map[skipped]*siteFeature{}}
	sha, err := readHashed(path, sites)
	if err != nil {
		return nil, fmt.Errorf("reading %s for its sites: %w", path, err)
	}

	for k, f := range sites.features {
		for _, m := range f.members {
			skips.siteIDs[k] = append(skips.siteIDs[k], m.SiteID)
		}
	}
	waySkips.siteIDs, missing.siteIDs = skips.siteIDs, skips.siteIDs
	rels := &relationsPass{sites: sites.features, members: map[int64]bool{}, oldStyle: map[int64][]oldStyleRelation{}, skips: skips}
	parking := newParkingReader()
	if err := readAgain(path, sha, "relations", &parkingRelations{rels, parking}); err != nil {
		return nil, err
	}

	first := &waysPass{sites: sites.features, nodesOf: map[int64]bool{}, members: rels.members, memberNodes: map[int64][]int64{}, oldStyle: rels.oldStyle, oldStyleSeen: map[int64]bool{}, skips: skips}

	if err := readAgain(path, sha, "ways", &parkingWays{first, parking}); err != nil {
		return nil, err
	}

	if err := rels.oldStyleMissing(first.oldStyleSeen); err != nil {
		return nil, err
	}

	second := &nodesPass{
		sites:      sites.features,
		stageNode:  stageNode,
		stageRoad:  stageRoad,
		ways:       first.ways,
		wayNodes:   first.nodesOf,
		coords:     map[int64][2]float64{},
		barrierIDs: map[int64]bool{},
	}

	points := parking.points(second)
	if err := readAgain(path, sha, "nodes", points); err != nil {
		return nil, err
	}

	ex := &Extract{
		parkingAreas:    parking.outlines(points.coords),
		SHA256:          sha,
		Timestamp:       second.timestamp,
		Barriers:        second.barriers,
		BarrierWays:     second.barrierWays,
		Junctions:       second.junctions,
		WayFeatures:     int64(len(first.ways)),
		BarrierFeatures: second.barrierFeatures,
		AreaFeatures:    int64(len(first.areaWays) + len(rels.areas)),
		Skipped:         skips.counts,
		SkippedWays:     waySkips.counts,
	}

	// A way whose geometry cannot be built is skipped and leaves the count of
	// ways read, as an area that cannot be drawn does below.
	for _, w := range first.ways {
		lons, lats, err := second.wayLine(w.ID, w.Nodes)
		if err != nil {
			if err := skipUnreadable(waySkips, 'w', w.ID, "", err); err != nil {
				return nil, fmt.Errorf("way %d carries an access key and %w, so its geometry cannot be built", w.ID, err)
			}

			ex.WayFeatures--

			continue
		}

		w.Lons, w.Lats = lons, lats
		if f := sites.features[skipped{'w', w.ID}]; f != nil {
			f.way = true
		}
		ex.Ways = append(ex.Ways, w)
	}

	// A skipped area leaves the count unless it contributes retained rings.
	// The writer checks every area sent for drawing.
	for _, a := range first.areaWays {
		area, err := second.wayArea(a)
		if err != nil {
			if err := skipUnreadable(skips, 'w', a.id, "", err); err != nil {
				return nil, fmt.Errorf("way %d is an area carrying an access key and %w, so its area cannot be drawn", a.id, err)
			}

			ex.AreaFeatures--

			continue
		}

		sites.addArea(ex, area, skips)
	}

	for _, r := range rels.areas {
		area, err := second.relationArea(r, first.memberNodes)
		if err != nil {
			if err := skipUnreadable(skips, 'r', r.id, r.kind, err); err != nil {
				return nil, fmt.Errorf("relation %d is a type=%s relation carrying an access key and %w, so its area cannot be drawn", r.id, r.kind, err)
			}
		}

		// A relation member can trigger a skip even if all direct ways
		// close. FR-146 requires a key on the relation itself.
		if skips.seen[skipped{'r', r.id}] {
			if r.siteOnly {
				ex.AreaFeatures--
				continue
			}
			area = second.retainedArea(r, first.memberNodes)
			if len(area.Lines) == 0 {
				ex.AreaFeatures--
				continue
			}
		}

		area.parkingRestricted = r.parkingRestricted
		if !area.partial && len(r.parkingRoles) > 0 {
			parts := make([][]int64, len(r.ways))
			for i, id := range r.ways {
				parts[i] = first.memberNodes[id]
			}
			area.parkingWKT = second.parkingOutline(parts, r.parkingRoles)
		}
		sites.addArea(ex, area, skips)
	}

	if err := sites.finish(ex, missing); err != nil {
		return nil, err
	}
	return ex, nil
}

// skipUnreadable skips the feature typ/id where err says why it cannot be
// drawn for a reason skippable names, and returns nil; any other error, and a
// reason skippable does not name, is returned and fails the read.
func skipUnreadable(skips *skipper, typ byte, id int64, kind string, err error) error {
	var u *unreadable
	if !errors.As(err, &u) {
		return err
	}

	return skips.skip(typ, id, kind, u.reason, u.member, u.msg)
}

// readAgain reads the file at path into h and fails unless it hashes to sha,
// the SHA-256 of the first read.
func readAgain(path, sha, what string, h osmpbf.Handler) error {
	again, err := readHashed(path, h)
	if err != nil {
		return fmt.Errorf("reading %s for its %s: %w", path, what, err)
	}

	if again != sha {
		return fmt.Errorf("%s changed while it was read: its SHA-256 was %s and then %s", path, sha, again)
	}

	return nil
}

// readHashed reads the file at path into h and returns its SHA-256.
func readHashed(path string, h osmpbf.Handler) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	sum := sha256.New()

	if err := osmpbf.Read(io.TeeReader(f, sum), h); err != nil {
		return "", err
	}

	// The reader stops at the last block; anything after it is part of the
	// file and of its identity.
	if _, err := io.Copy(sum, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(sum.Sum(nil)), nil
}

// order holds a pass to the file order the format's Sort.Type_then_ID gives —
// every node before every way, every way before every relation — which both
// passes rely on: a barrier is known before the ways referencing it are read.
// A file in another order is refused rather than read partly.
type order struct{ seen int }

func (o *order) at(kind int, what string) error {
	if kind < o.seen {
		return fmt.Errorf("a %s after a later kind of object: the file is not sorted nodes, then ways, then relations", what)
	}

	o.seen = kind

	return nil
}

// areaRelationTypes are the relation types OpenStreetMap defines as areas: a
// multipolygon (wiki `Relation:multipolygon`) and a boundary, which the wiki's
// `Relation:boundary` says is "defined in a similar manner as multipolygons:
// they must contain at least one outer way". A relation of another type — a
// route, a site, a restriction — is not one, and is passed over. Narrowing
// this set is a change to a safety rule (`Architecture.md § What the tables
// hold`).
var areaRelationTypes = map[string]bool{"multipolygon": true, "boundary": true}

// relationsPass collects the area relations carrying any of the keys, and the
// ways they name, and the old-style area relations, by the ways they name.
type relationsPass struct {
	order
	sites   map[skipped]*siteFeature
	areas   []areaRelation
	members map[int64]bool

	// oldStyle holds, for each way an old-style area relation names, the
	// relations naming it, in the order they were read; oldStyleRels holds
	// those relations in that order, with the ways each names.
	oldStyle     map[int64][]oldStyleRelation
	oldStyleRels []oldStyleRelation

	skips *skipper
}

// oldStyleRelation is an area relation of the older tagging: its id, its type
// and the ways it names.
type oldStyleRelation struct {
	id   int64
	kind string
	ways []int64
}

// oldStyleMissing skips each old-style area relation naming a way the file
// does not hold, given the member ways the ways pass saw, naming the first
// such way. Such a way cannot be checked for a marking, and it may be the one
// that carries it (#301, AC8; ADR-0009).
func (p *relationsPass) oldStyleMissing(seen map[int64]bool) error {
	for _, r := range p.oldStyleRels {
		for _, w := range r.ways {
			if !seen[w] {
				if err := p.skips.skip('r', r.id, r.kind, SkipMissingWay, w, fmt.Sprintf(
					"an old-style relation carrying no key that defines a feature names way %d, which the file does not hold, so whether it carries the marking of the area the relation draws cannot be checked (#301)", w)); err != nil {
					return err
				}

				break
			}
		}
	}

	return nil
}

// featureKeys are the keys that say what feature an element is: the top-level
// keys of OpenStreetMap's wiki page `Top-level tag`, "those that define the
// nature of map features", both its tables, for standalone and for dependent
// elements, as revision 2875567 (17 July 2025) lists them; read on 16 November
// 2026. Any other key, `area=yes`, `layer`, `alt_name` and `wikidata` among
// them, describes no feature, and neither do the twelve access keys, which a
// relation carrying is read as an area of its own (relationsPass.Relation).
// The list is a ceiling: adding a key makes fewer relations old-style, so it
// is a change to a safety rule (`Architecture.md § Loading from the extract
// the tiles are built from`), and removing one warns of more relations and
// skips no area that is read today.
var featureKeys = map[string]bool{
	"advertising": true, "aerialway": true, "aeroway": true, "amenity": true, "barrier": true,
	"boundary": true, "building": true, "club": true, "craft": true, "departures_board": true,
	"education": true, "emergency": true, "geological": true, "healthcare": true, "highway": true,
	"historic": true, "landcover": true, "landuse": true, "leisure": true, "man_made": true,
	"military": true, "natural": true, "office": true, "piste:type": true, "place": true,
	"power": true, "public_transport": true, "railway": true, "route": true, "shop": true,
	"telecom": true, "tourism": true, "waterway": true,

	"addr:interpolation": true, "allotments": true, "area:highway": true, "attraction": true,
	"building:part": true, "bridge:support": true, "cemetery": true, "entrance": true, "ford": true,
	"golf": true, "indoor": true, "junction": true, "noexit": true, "playground": true,
	"roller_coaster": true, "traffic_calming": true, "traffic_sign": true,
}

// oldStyleTags reports whether an area relation's tags are those of the older
// tagging, which puts the feature's tags on its ring's ways (`RD-087`,
// `RD-093`): it carries no key that defines a feature (featureKeys). Such a relation
// describes no feature of its own, so a member way carrying an access key and
// taken neither as an area nor as a road (one carrying `highway`, whose
// marking is its own, the Owner's decision on PR #306) marks the area the
// relation draws, and the relation is skipped with a warning (waysPass.Way,
// ADR-0009); so is one naming a member relation, whose ways the guard does not
// check (relationsPass.Relation). The test is the lead's ruling on
// PR #306, cycle 2: a key the list does not name, `area=yes` or `wikidata`,
// can no longer hide the marking.
func oldStyleTags(tags map[string]string) bool {
	for k := range tags {
		if featureKeys[k] {
			return false
		}
	}

	return true
}

// areaRelation holds effective values and direct ways in member order.
type areaRelation struct {
	id                int64
	kind              string
	values            Values
	ways              []int64
	siteOnly          bool // included through site membership alone
	parkingRestricted bool
	parkingRoles      []string
}

func (p *relationsPass) Header(osmpbf.Header) error { return nil }

func (p *relationsPass) Node(osmpbf.Node) error { return p.at(0, "node") }

func (p *relationsPass) Way(osmpbf.Way) error { return p.at(1, "way") }

func (p *relationsPass) Relation(r osmpbf.Relation) error {
	if err := p.at(2, "relation"); err != nil {
		return err
	}

	kind := r.Tags["type"]
	f := p.sites[skipped{'r', r.ID}]
	if f != nil {
		f.found = true
	}
	if !areaRelationTypes[kind] {
		return nil
	}

	v, ownKeys := valuesOf(r.Tags)
	restricted := r.Tags["amenity"] == "parking" && siteMarked(v)
	// Site evidence can supply an area independently of the old-style
	// guard. Keep checking raw tags for warnings about its ring ways.
	oldStyle := !ownKeys && oldStyleTags(r.Tags)
	carrying := ownKeys || f != nil
	if f != nil {
		f.own, f.parking = v, r.Tags["amenity"] == "parking"
		v = f.effective()
	}
	if !carrying && !oldStyle {
		return nil
	}

	// The old-style guard and access exclusions ignore member roles. A node
	// encloses nothing under any reading: it adds no area and carries no
	// area's marking.
	var ways []int64

	for _, m := range r.Members {
		switch m.Type {
		case osmpbf.MemberWay:
			ways = append(ways, m.Ref)
		case osmpbf.MemberRelation:
			// Neither the area reader takes a member relation's linework
			// nor the guard its ways (#301, AC7).
			err := p.skips.skip('r', r.ID, kind, SkipRelationMember, m.Ref, fmt.Sprintf(
				"names relation %d as a member, whose ways this reader does not take", m.Ref))
			if err != nil || !carrying {
				return err
			}
			// Keep gathering direct ways for FR-146, never descend into the member.
		case osmpbf.MemberNode:
		}
	}

	if oldStyle {
		o := oldStyleRelation{id: r.ID, kind: kind, ways: ways}

		for _, w := range ways {
			p.oldStyle[w] = append(p.oldStyle[w], o)
		}

		p.oldStyleRels = append(p.oldStyleRels, o)
		if !carrying {
			return nil
		}
	}

	if len(ways) == 0 {
		return p.skips.skip('r', r.ID, kind, SkipNoWay, 0, "carries an access key and names no way, so its area cannot be drawn")
	}

	for _, w := range ways {
		p.members[w] = true
	}

	a := areaRelation{id: r.ID, kind: kind, values: v, ways: ways, siteOnly: !ownKeys, parkingRestricted: restricted}
	if restricted && kind == "multipolygon" && len(ways) == len(r.Members) {
		for _, m := range r.Members {
			a.parkingRoles = append(a.parkingRoles, m.Role)
		}
	}
	p.areas = append(p.areas, a)

	return nil
}

// waysPass collects the ways carrying any of the keys, the closed ways that
// are areas carrying them, the nodes of the area relations' member ways, and
// the nodes of all three.
type waysPass struct {
	order
	sites   map[skipped]*siteFeature
	ways    []Way
	nodesOf map[int64]bool

	areaWays    []areaWay
	members     map[int64]bool
	memberNodes map[int64][]int64

	// oldStyle is the relations pass's; oldStyleSeen holds every member way
	// of an old-style relation the file holds, carrying a key or not.
	oldStyle     map[int64][]oldStyleRelation
	oldStyleSeen map[int64]bool

	skips *skipper
}

// areaWay is a closed way that is an area carrying any of the keys.
type areaWay struct {
	id                int64
	values            Values
	nodes             []int64
	parkingRestricted bool
}

// areaOnlyHighway are the `highway` values OpenStreetMap documents on areas
// and never on ways: each value's wiki page (`Tag:highway=<value>`) states
// `onWay = no` and `onArea = yes`. Read on 16 November 2026 over every `highway`
// value taginfo lists among the 300 most used with a wiki page; PR #296 records
// the query. A closed way carrying one is an area whether or not it is tagged
// `area=yes`, as `highway=rest_area` and `highway=services` are found without it.
// Narrowing this set is a change to a safety rule (`Architecture.md § What the
// tables hold`).
var areaOnlyHighway = map[string]bool{"rest_area": true, "services": true, "trailhead": true, "turntable": true}

// areaOnlyTags contains exact pairs from the six D5 extracts dated 19 Dec
// 2026. PR #315 records the query and English wiki reading of 20 Dec 2026
// (RD-088, #302). Require explicit onWay=no and onArea=yes on Tag, or on
// the original Key if Tag is missing or redirects. Never follow redirects
// or generalize a Key reading to values outside the observed population.
// Narrowing this set changes a safety rule.
//
// Observed pairs © OpenStreetMap contributors, ODbL 1.0, via Geofabrik.
// https://www.openstreetmap.org/copyright
var areaOnlyTags = map[[2]string]bool{
	{"accommodation", "yes"}:                                true,
	{"addr:unit", "RÄJK Palolammen varastoalue"}:            true,
	{"aeroway", "apron"}:                                    true,
	{"aeroway", "helipad"}:                                  true,
	{"alcohol", "no"}:                                       true,
	{"amenity", "biergarten"}:                               true,
	{"amenity", "boat_storage"}:                             true,
	{"amenity", "fuel"}:                                     true,
	{"amenity", "marketplace"}:                              true,
	{"amenity", "parking"}:                                  true,
	{"amenity", "parking_space"}:                            true,
	{"amenity", "recycling"}:                                true,
	{"amenity", "shelter"}:                                  true,
	{"amenity", "social_facility"}:                          true,
	{"amenity", "theatre"}:                                  true,
	{"amenity", "traffic_park"}:                             true,
	{"amenity", "training"}:                                 true,
	{"amenity", "waste_disposal"}:                           true,
	{"animal", "dogarea"}:                                   true,
	{"area:highway", "bus_stop"}:                            true,
	{"area:highway", "footway"}:                             true,
	{"area:highway", "living_street"}:                       true,
	{"area:highway", "parking"}:                             true,
	{"area:highway", "pedestrian"}:                          true,
	{"area:highway", "platform"}:                            true,
	{"area:highway", "residential"}:                         true,
	{"area:highway", "service"}:                             true,
	{"area:highway", "track"}:                               true,
	{"area:highway", "traffic_island"}:                      true,
	{"area:highway", "turning_circle"}:                      true,
	{"area:highway", "yes"}:                                 true,
	{"artist:wikidata", "Q1691084"}:                         true,
	{"atm", "yes"}:                                          true,
	{"attraction", "animal"}:                                true,
	{"attraction", "swing_carousel"}:                        true,
	{"bar", "yes"}:                                          true,
	{"building", "elevator"}:                                true,
	{"building", "garage"}:                                  true,
	{"building", "garages"}:                                 true,
	{"building", "industrial"}:                              true,
	{"building", "lift"}:                                    true,
	{"building", "parking"}:                                 true,
	{"building", "roof"}:                                    true,
	{"building", "service"}:                                 true,
	{"building", "shed"}:                                    true,
	{"building", "shopping_centre"}:                         true,
	{"building", "transportation"}:                          true,
	{"building", "yes"}:                                     true,
	{"building:colour", "#4D445C"}:                          true,
	{"building:colour", "#c56847"}:                          true,
	{"building:colour", "#cccccc"}:                          true,
	{"building:colour", "brown"}:                            true,
	{"building:colour", "grey"}:                             true,
	{"building:colour", "white"}:                            true,
	{"building:levels", "*"}:                                true,
	{"building:levels", "0"}:                                true,
	{"building:levels", "1"}:                                true,
	{"building:levels", "2"}:                                true,
	{"building:levels", "3"}:                                true,
	{"building:levels", "4"}:                                true,
	{"building:levels:underground", "1"}:                    true,
	{"building:material", "brick"}:                          true,
	{"building:material", "concrete"}:                       true,
	{"building:material", "glass"}:                          true,
	{"building:material", "wood"}:                           true,
	{"building:min_level", "1"}:                             true,
	{"building:min_level", "2"}:                             true,
	{"building:min_level", "3"}:                             true,
	{"building:part", "elevator"}:                           true,
	{"building:part", "yes"}:                                true,
	{"cabins", "yes"}:                                       true,
	{"camp_site", "serviced"}:                               true,
	{"capacity:persons", "0"}:                               true,
	{"capacity:persons", "21"}:                              true,
	{"capacity:persons", "32"}:                              true,
	{"capacity:persons", "33"}:                              true,
	{"capacity:persons", "41"}:                              true,
	{"caravans", "no"}:                                      true,
	{"caravans", "yes"}:                                     true,
	{"craft", "builder"}:                                    true,
	{"cuisine", "canteen"}:                                  true,
	{"cuisine", "regional"}:                                 true,
	{"delivery", "yes"}:                                     true,
	{"delivery:conditional", "yes @ (market; events)"}:      true,
	{"depot", "bus"}:                                        true,
	{"depot", "car"}:                                        true,
	{"designation", "common"}:                               true,
	{"drinking_water", "no"}:                                true,
	{"drinking_water", "yes"}:                               true,
	{"emergency", "assembly_point"}:                         true,
	{"fhrs:id", "104459"}:                                   true,
	{"fireplace", "no"}:                                     true,
	{"food", "yes"}:                                         true,
	{"garden:type", "roof_garden"}:                          true,
	{"golf", "tee"}:                                         true,
	{"historic", "memorial"}:                                true,
	{"ice_cream", "yes"}:                                    true,
	{"indoor", "area"}:                                      true,
	{"indoor", "corridor"}:                                  true,
	{"indoor", "room"}:                                      true,
	{"industrial", "depot"}:                                 true,
	{"industrial", "power"}:                                 true,
	{"industrial", "test_track"}:                            true,
	{"internet_access", "wlan"}:                             true,
	{"internet_access:fee", "no"}:                           true,
	{"internet_access:fee", "yes"}:                          true,
	{"internet_access:operator", "Vodafone"}:                true,
	{"internet_access:operator", "regensburg.freifunk.net"}: true,
	{"internet_access:password", "yes"}:                     true,
	{"internet_access:ssid", "@BayernWLAN"}:                 true,
	{"internet_access:ssid", "eduroam"}:                     true,
	{"internet_access:ssid", "regensburg.freifunk.net"}:     true,
	{"junction", "yes"}:                                     true,
	{"landuse", "cemetery"}:                                 true,
	{"landuse", "college_court"}:                            true,
	{"landuse", "commercial"}:                               true,
	{"landuse", "common"}:                                   true,
	{"landuse", "depot"}:                                    true,
	{"landuse", "farmyard"}:                                 true,
	{"landuse", "grass"}:                                    true,
	{"landuse", "industrial"}:                               true,
	{"landuse", "meadow"}:                                   true,
	{"landuse", "military"}:                                 true,
	{"landuse", "railway"}:                                  true,
	{"landuse", "recreation_ground"}:                        true,
	{"landuse", "retail"}:                                   true,
	{"landuse", "storage"}:                                  true,
	{"landuse", "yard"}:                                     true,
	{"leisure", "common"}:                                   true,
	{"leisure", "outdoor_seating"}:                          true,
	{"leisure", "park"}:                                     true,
	{"leisure", "pitch"}:                                    true,
	{"leisure", "playground"}:                               true,
	{"leisure", "schoolyard"}:                               true,
	{"leisure", "sports_centre"}:                            true,
	{"man_made", "bridge"}:                                  true,
	{"man_made", "courtyard"}:                               true,
	{"man_made", "heap"}:                                    true,
	{"manufacturer", "Braun Aufzüge"}:                       true,
	{"manufacturer", "Hütter Aufzüge"}:                      true,
	{"manufacturer", "KONE"}:                                true,
	{"manufacturer", "Kone"}:                                true,
	{"manufacturer", "OMER s.p.a"}:                          true,
	{"manufacturer", "OTIS"}:                                true,
	{"manufacturer", "OTIS GmbH & Co. OHG"}:                 true,
	{"manufacturer", "SBF-VISA Group"}:                      true,
	{"manufacturer", "Stadler"}:                             true,
	{"manufacturer", "Tepper Aufzüge GmbH"}:                 true,
	{"manufacturer", "Thyssen"}:                             true,
	{"manufacturer", "ThyssenKrupp"}:                        true,
	{"manufacturer", "kone"}:                                true,
	{"markings", "no"}:                                      true,
	{"memorial", "sculpture"}:                               true,
	{"memorial", "war_memorial"}:                            true,
	{"military", "danger_area"}:                             true,
	{"military", "parade_ground"}:                           true,
	{"military", "range"}:                                   true,
	{"military", "training_area"}:                           true,
	{"military", "yes"}:                                     true,
	{"military_service", "army"}:                            true,
	{"mooring", "ferry"}:                                    true,
	{"natural", "sand"}:                                     true,
	{"noaddress", "yes"}:                                    true,
	{"not:amenity", "parking"}:                              true,
	{"nudism", "permissive"}:                                true,
	{"operator:website", "https://www.teboil.fi/"}:          true,
	{"orientation", "parallel"}:                             true,
	{"orientation", "perpendicular"}:                        true,
	{"park_ride", "no"}:                                     true,
	{"park_ride", "yes"}:                                    true,
	{"parking", "lane"}:                                     true,
	{"parking", "layby"}:                                    true,
	{"parking", "no"}:                                       true,
	{"parking", "street_side"}:                              true,
	{"parking", "surface"}:                                  true,
	{"parking", "underground"}:                              true,
	{"parking", "yes"}:                                      true,
	{"parking_space", "emergency"}:                          true,
	{"pet", "no"}:                                           true,
	{"picnic_table", "no"}:                                  true,
	{"picnic_table", "yes"}:                                 true,
	{"place", "square"}:                                     true,
	{"playground", "climbingframe"}:                         true,
	{"power_supply", "yes"}:                                 true,
	{"public_transport", "station"}:                         true,
	{"recycling_type", "centre"}:                            true,
	{"ref:manufacturer_inventory", "046953"}:                true,
	{"ref:manufacturer_inventory", "47NK6857"}:              true,
	{"ref:operator_inventory", "10028021"}:                  true,
	{"ref:operator_inventory", "10179981"}:                  true,
	{"ref:operator_inventory", "10606131"}:                  true,
	{"restaurant", "yes"}:                                   true,
	{"restriction", "loading_only"}:                         true,
	{"restriction", "no_stopping"}:                          true,
	{"roof:colour", "#606060"}:                              true,
	{"roof:colour", "#828095"}:                              true,
	{"roof:colour", "#B28E98"}:                              true,
	{"roof:colour", "black"}:                                true,
	{"roof:colour", "gray"}:                                 true,
	{"roof:colour", "lightgrey"}:                            true,
	{"roof:levels", "0"}:                                    true,
	{"roof:levels", "1"}:                                    true,
	{"roof:material", "glass"}:                              true,
	{"roof:material", "metal"}:                              true,
	{"roof:material", "metal_sheet"}:                        true,
	{"roof:material", "roof_tiles"}:                         true,
	{"roof:shape", "flat"}:                                  true,
	{"roof:shape", "gabled"}:                                true,
	{"roof:shape", "pyramidal"}:                             true,
	{"room", "corridor"}:                                    true,
	{"room", "elevator"}:                                    true,
	{"room", "stairs"}:                                      true,
	{"room", "yes"}:                                         true,
	{"sanitary_dump_station", "yes"}:                        true,
	{"shelter_type", "weather_shelter"}:                     true,
	{"shower", "no"}:                                        true,
	{"shower", "yes"}:                                       true,
	{"smoking", "no"}:                                       true,
	{"smoking", "separated"}:                                true,
	{"smoking", "yes"}:                                      true,
	{"social_facility", "drogenkonsumplatz"}:                true,
	{"social_facility:for", "drug_addicted"}:                true,
	{"sport", "horse_riding"}:                               true,
	{"sport", "rc_car"}:                                     true,
	{"sport", "skateboard"}:                                 true,
	{"sport", "speedway"}:                                   true,
	{"stairs", "yes"}:                                       true,
	{"supervised", "camera"}:                                true,
	{"supervised", "no"}:                                    true,
	{"supervised", "yes"}:                                   true,
	{"tents", "yes"}:                                        true,
	{"theatre:genre", "drama"}:                              true,
	{"toilets", "no"}:                                       true,
	{"toilets", "yes"}:                                      true,
	{"toilets:wheelchair", "limited"}:                       true,
	{"toilets:wheelchair", "no"}:                            true,
	{"toilets:wheelchair", "yes"}:                           true,
	{"tourism", "camp_site"}:                                true,
	{"tourism", "viewpoint"}:                                true,
	{"training", "driving"}:                                 true,
	{"washing_machine", "yes"}:                              true,
	{"zoo", "petting_zoo"}:                                  true,
}

// isArea only adds to the ways retained by waysPass. An explicit area=no
// does not override any of the positive evidence.
func isArea(w osmpbf.Way) bool {
	if len(w.Nodes) < 2 || w.Nodes[0] != w.Nodes[len(w.Nodes)-1] {
		return false
	}

	highway, ok := w.Tags["highway"]
	if !ok || w.Tags["area"] == "yes" || areaOnlyHighway[highway] {
		return true
	}

	for key, value := range w.Tags {
		if key != "highway" && areaOnlyTags[[2]string{key, value}] {
			return true
		}
	}

	return false
}

func (p *waysPass) Header(osmpbf.Header) error { return nil }

func (p *waysPass) Node(osmpbf.Node) error { return p.at(0, "node") }

func (p *waysPass) Way(w osmpbf.Way) error {
	if err := p.at(1, "way"); err != nil {
		return err
	}

	if p.members[w.ID] {
		p.memberNodes[w.ID] = slices.Clone(w.Nodes)
		p.keep(w.Nodes)
	}

	if _, ok := p.oldStyle[w.ID]; ok {
		p.oldStyleSeen[w.ID] = true
	}

	v, carrying := valuesOf(w.Tags)
	f := p.sites[skipped{'w', w.ID}]
	if !carrying && f == nil {
		return nil
	}
	area := isArea(w)
	restricted := w.Tags["amenity"] == "parking" && siteMarked(v)
	if f != nil {
		area = area || (f.perimeterWay && len(w.Nodes) >= 2 && w.Nodes[0] == w.Nodes[len(w.Nodes)-1])
		f.found, f.own, f.parking = true, v, area && w.Tags["amenity"] == "parking"
		v = f.effective()
	}

	p.keep(w.Nodes)

	p.ways = append(p.ways, Way{ID: w.ID, Values: v, Nodes: slices.Clone(w.Nodes)})

	if area {
		p.areaWays = append(p.areaWays, areaWay{id: w.ID, values: v, nodes: slices.Clone(w.Nodes), parkingRestricted: restricted})

		return nil
	}

	// A road keeps its marking as a road's: it is in access_way, where the
	// route reads it, and it does not make the relation old-style (the
	// Owner's decision on PR #306). Only a marked member that is neither an
	// area nor a road can hold the marking of the area the relation draws.
	if _, road := w.Tags["highway"]; road || !carrying {
		return nil
	}

	for _, r := range p.oldStyle[w.ID] {
		if err := p.skips.skip('r', r.id, r.kind, SkipOldStyleMarkedMember, w.ID, fmt.Sprintf(
			"an old-style relation carrying no key that defines a feature names way %d, which carries an access key and is neither an area nor a road, so the marking of the area the relation draws is read as the way's (#301)", w.ID)); err != nil {
			return err
		}
	}

	return nil
}

func (p *waysPass) keep(nodes []int64) {
	for _, n := range nodes {
		p.nodesOf[n] = true
	}
}

func (p *waysPass) Relation(osmpbf.Relation) error { return p.at(2, "relation") }

// nodesPass collects the barriers, the coordinates of the first pass's ways'
// nodes, the barriers' referencing ways and the junctions.
type nodesPass struct {
	sites     map[skipped]*siteFeature
	stageNode func(osmpbf.Node) error
	stageRoad func(osmpbf.Way) error
	order
	ways      []Way
	wayNodes  map[int64]bool
	timestamp time.Time

	coords          map[int64][2]float64
	barriers        []Barrier
	barrierIDs      map[int64]bool
	barrierFeatures int64
	barrierWays     []Pair
	junctions       []Pair
}

func (p *nodesPass) Header(h osmpbf.Header) error {
	p.timestamp = h.ReplicationTimestamp

	return nil
}

func (p *nodesPass) Node(n osmpbf.Node) error {
	if err := p.at(0, "node"); err != nil {
		return err
	}

	if p.stageNode != nil {
		if err := p.stageNode(n); err != nil {
			return err
		}
	}
	if p.wayNodes[n.ID] {
		p.coords[n.ID] = [2]float64{n.Longitude, n.Latitude}
	}

	v, carrying := valuesOf(n.Tags)
	if f := p.sites[skipped{'n', n.ID}]; f != nil {
		f.found, f.own, f.parking = true, v, n.Tags["amenity"] == "parking"
		// FR-143: offer evidence alone never creates a barrier. Preserve
		// independent restrictions and explicitly tagged physical barriers.
		if _, barrier := n.Tags["barrier"]; f.parking && !barrier && !siteMarked(v) {
			return nil
		}
	}
	if !carrying {
		return nil
	}

	p.barrierFeatures++
	p.barrierIDs[n.ID] = true

	b := Barrier{ID: n.ID, Values: v, Lon: n.Longitude, Lat: n.Latitude}
	if kind, ok := n.Tags["barrier"]; ok {
		b.Barrier = &kind
	}

	p.barriers = append(p.barriers, b)

	return nil
}

func (p *nodesPass) Way(w osmpbf.Way) error {
	if err := p.at(1, "way"); err != nil {
		return err
	}
	if p.stageRoad != nil {
		if err := p.stageRoad(w); err != nil {
			return err
		}
	}

	_, highway := w.Tags["highway"]

	seenBarrier, seenJunction := map[int64]bool{}, map[int64]bool{}

	for _, n := range w.Nodes {
		if p.barrierIDs[n] && !seenBarrier[n] {
			seenBarrier[n] = true
			p.barrierWays = append(p.barrierWays, Pair{Way: w.ID, Node: n})
		}

		if highway && p.wayNodes[n] && !seenJunction[n] {
			seenJunction[n] = true
			p.junctions = append(p.junctions, Pair{Way: w.ID, Node: n})
		}
	}

	return nil
}

func (p *nodesPass) Relation(osmpbf.Relation) error { return p.at(2, "relation") }

// wayLine is a way's line, refused where it has fewer than two nodes or names
// a node the file does not hold.
func (p *nodesPass) wayLine(id int64, nodes []int64) (lons, lats []float64, err error) {
	if len(nodes) < 2 {
		return nil, nil, cannotDraw(SkipTooFewNodes, 0, "has %d node(s), too few for a line", len(nodes))
	}

	return p.line(nodes)
}

// line returns the coordinates of the nodes, in their order, refused with
// SkipMissingNode, naming the node, where the file does not hold one.
func (p *nodesPass) line(nodes []int64) (lons, lats []float64, err error) {
	lons, lats = make([]float64, len(nodes)), make([]float64, len(nodes))

	for i, n := range nodes {
		c, ok := p.coords[n]
		if !ok {
			return nil, nil, cannotDraw(SkipMissingNode, n, "references node %d, which the file does not hold", n)
		}

		lons[i], lats[i] = c[0], c[1]
	}

	return lons, lats, nil
}

// wayArea is a closed way's area, refused where its nodes are not all in the
// file or are too few to enclose anything: a ring of fewer than three distinct
// nodes encloses nothing. ReadFile skips an area refused for either.
func (p *nodesPass) wayArea(a areaWay) (Area, error) {
	if len(a.nodes) < 4 {
		return Area{}, cannotDraw(SkipDegenerateRing, a.id, "is closed with %d node(s), too few to enclose an area", len(a.nodes))
	}

	lons, lats, err := p.line(a.nodes)
	if err != nil {
		return Area{}, err
	}

	area := Area{
		Type: 'w', ID: a.id, Values: a.values,
		Lines:             []Line{{Way: a.id, Lons: lons, Lats: lats}},
		parkingRestricted: a.parkingRestricted,
	}
	if a.parkingRestricted {
		area.parkingWKT = p.parkingOutline([][]int64{a.nodes}, []string{"outer"})
	}
	return area, nil
}

// relationArea gathers an area relation's linework, and refuses it unless every
// member way is in the file with all its nodes and the linework closes: each
// node at which a member way ends must be an end of an even number of them,
// counting both ends of a way, so every way lies on a closed ring and PostGIS
// can draw an area from all of it, none left dangling. Access exclusions ignore roles:
// every member way's linework is taken, an inner ring's included (write.go).
// ReadFile skips an area refused here (ADR-0009).
func (p *nodesPass) relationArea(r areaRelation, memberNodes map[int64][]int64) (Area, error) {
	area := Area{Type: 'r', ID: r.id, Kind: r.kind, Values: r.values}
	ends := map[int64]int{}

	for _, id := range r.ways {
		nodes, ok := memberNodes[id]
		if !ok {
			return Area{}, cannotDraw(SkipMissingWay, id, "names way %d, which the file does not hold", id)
		}

		if len(nodes) < 2 {
			return Area{}, cannotDraw(SkipDegenerateRing, id, "names way %d, which has %d node(s)", id, len(nodes))
		}

		lons, lats, err := p.line(nodes)
		if err != nil {
			return Area{}, cannotDraw(SkipMissingNode, id, "names way %d, which %v", id, err)
		}

		ends[nodes[0]]++
		ends[nodes[len(nodes)-1]]++

		area.Lines = append(area.Lines, Line{Way: id, Lons: lons, Lats: lats})
	}

	for _, n := range sortedIDs(ends) {
		if ends[n]%2 != 0 {
			return Area{}, cannotDraw(SkipRingNotClosed, 0, "its member ways do not close into rings: %d of their ends lie at node %d", ends[n], n)
		}
	}

	return area, nil
}

// sortedIDs is m's keys in order, so an error names the same node each run.
func sortedIDs(m map[int64]int) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}

	slices.Sort(out)

	return out
}
