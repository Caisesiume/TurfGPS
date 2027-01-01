// Package planner plans a journey from an origin to a destination, through any
// intermediate destinations the user entered, in the order entered, none of them
// dropped or replaced — `FR-001`, `FR-002`, `FR-003`, `FR-004`.
//
// IT DECLARES THE PORT AND HOLDS NO ADAPTER. Routes come through
// RoutingProvider, the routing half of the `RoutingProvider` port in
// `Architecture.md § Ports and adapters`. The first adapter behind it is
// Valhalla, and it is #6's; nothing here may import a concrete provider, so the
// planner is tested against a fake and runs unchanged against whichever adapter
// the composition root registers.
//
// THE REQUIRED LOCATIONS ARE THE REQUEST'S, NEVER THE ROUTE'S. A journey's first
// location is the entered origin and its last is the entered destination, which
// is `FR-001`'s acceptance, and they are taken from the request rather than read
// back off the route geometry: an engine snaps a location to its own graph, so
// the first vertex of a route is generally near the origin and not at it. The
// intermediate destinations between them are the request's too, for the same
// reason.
//
// THE ENTERED ORDER IS NEVER CHANGED. The intermediate destinations are the
// journey's mandatory waypoints, and `SPECIFICATION.md § Primary use case` lets
// planning choose the roads between consecutive required locations but never
// reorder them (`FR-003`): a shorter journey in another order is a different
// journey from the one the user has to make. Each leg is routed between one
// required location and the next, in the order entered, and nothing here
// compares orders.
//
// THE ENTERED WAYPOINTS ARE NEVER DROPPED OR REPLACED EITHER (`FR-004`, #3). A
// waypoint that makes the journey costlier is still visited, and a nearby
// location that would score better is never visited in its place. Every journey
// alternative leaves Plan or GeneralRoutes through requireEnteredWaypoints,
// including each general road route produced for FR-058.
//
// A RETURN TO THE ORIGIN NEEDS A *THERE* TO DRIVE OUT TO (`FR-012`, #5). A
// request whose destination is its origin is refused unless it names an
// intermediate destination distinct from that location: without one the base
// route is zero-length, and every minute driven would price as additional
// time. Distinct means a different location named — the coordinates differ —
// and never a location some distance away: a tolerance for an intermediate
// lying near the origin would be a constant with no home in
// `CalculationSpecification.md`. This refuses on what the request names and
// never plans: a return with a distinct intermediate is planned as any
// journey through intermediate destinations is (`FR-002`).
//
// A JOURNEY IS PLANNED FROM WHATEVER LOCAL ZONE COPY IS HELD, AND REFUSED ONLY
// WHERE NONE IS (#33). `FR-024` and `FR-033` are one gate reading one input,
// and that input is ZoneSnapshot.Held: whether the system holds a local synced copy
// of the zone set at all. A copy mid-refresh, a copy as old as the staleness
// bound of `Architecture.md § Retrieving zones`, and a copy older than it, or
// with no refresh on record, are all held, so all are planned from. The gate
// never reads the copy's age, because the only answer age may change is what a
// result says about itself, never whether it is produced: `FR-033`'s
// `Rationale` warns that a gate refusing more often than absence requires
// fails the half that keeps the product working.
//
// EVERY CAR LEG IS CHECKED AGAINST THE ACCESS MARKINGS BEFORE IT IS USED
// (#255, `Architecture.md § The route check`, ADR-0008). A route comes back from
// the RoutingProvider as the OpenStreetMap ways it runs along, each with its
// stretch of shape; the AccessMarkings port says which markings those cross;
// and a leg crossing any in transit is refused. Refused means not produced:
// there is no least-bad crossing (`FR-125`'s third criterion). The routing
// provider is reached from one method only, checkedLeg, so no route reaches a
// journey by another path (#255 AC4); `checkedleg_test.go` holds that to the
// source.
//
// A LEG MAY RUN ALONG MARKED WAYS ONLY ON THE RUN AT A LOCATION THE USER
// ENTERED (#248, `FR-126`, `RD-056`, `RD-057`, `RD-061`). Every location of a
// Request is one the user entered, so both ends of every leg are such
// locations today; the stopping positions the system chooses are #256's, and
// a leg's ends carry whether each was entered (legEnds) so that #256 passes
// false where it was not. At an entered end, the leg's leading — or trailing —
// edges along marked ways are the run if they are one stretch that ends where
// the leg meets an unmarked way and carries no more marked length than the
// least that joins the location to one, both measured by the AccessMarkings
// port along the geometry the tables hold (`§ The route check`, step 4).
// Everything else on the leg is in transit (`FR-125`'s fourth criterion), and
// a run whose least is undefined refuses the leg. run.go holds the reading.
//
// WHERE NOTHING AVOIDS A MARKING BETWEEN TWO LOCATIONS THE USER ENTERED, THE
// LEG IS WARNED, NOT REFUSED (#271, `FR-129`, `FR-130`, `FR-131`, `RD-067`,
// `RD-068`). Where avoidance ends because the provider finds no route keeping
// off the places (ErrNoRoute), and both ends of the leg are locations the user
// entered, the leg is produced as a warned leg instead of refused: its Warned
// set, and every marked stretch on it, the run's included, named in Marked
// where it lies on the shape. It carries no marking a connection avoids: the
// provider is asked, marking by marking, for a connection keeping off it and
// crossing nothing the leg does not, and the leg is replaced by any it finds
// (`FR-130`). warned.go holds the reading. Only ErrNoRoute opens it, and only
// where the provider then says it kept a route off no way but the ones the
// places were found on (Exclusions) — a provider that fails otherwise, an
// avoidance bound spent, or an exclusion reaching another road has shown
// nothing unavoidable and leaves the leg refused — and a leg one end of which
// is a stopping position the system chose is never warned.
//
// A REFUSED LEG IS ASKED FOR AGAIN, AVOIDING WHAT IT CROSSED (ADR-0008 D4,
// `§ Avoiding, not only refusing`). The provider is told the places the check
// found — a point on each marked way in transit, each marked barrier in
// transit, and a point on each way of a run longer than the least that the
// least does not use — and its new answer is checked from the start. The run's
// own ways are never avoided. Avoidance is how a leg avoiding a marking is
// produced; the check is what makes it safe, so a provider that ignores what
// it is told gives a refused leg, never a crossing one. How many times a leg
// is asked for again is configured (AvoidUpTo); where that is spent, or the
// provider finds nothing keeping off the places, the leg is refused with the
// crossings of the last answer checked — a lost leg, never an unsafe one. Only
// the answer that passed reaches the journey, never one that was refused.
//
// EVERY ANSWER'S ENDS ARE HELD TO THE END TOLERANCE (#250). The provider
// places a leg's ends on its own graph, and an answer whose first vertex lies
// farther from the location the leg leaves, or whose last lies farther from
// the location it reaches, than the configured tolerance refuses the leg, the
// answers to avoidance and the warned leg's search included; with no
// tolerance configured no leg is served. ends.go holds the reading.
//
// THE MARKINGS AND THE ROUTING DATA MUST COME FROM ONE EXTRACT, or nothing is
// planned. A way absent from the markings reads as unmarked, which is true only
// of the extract the tables were loaded from, so the planner reads the SHA-256
// each side reports when it starts a journey and again before it returns one,
// and refuses the journey where either cannot be read, where they differ, or
// where either changed between the reads (`§ Loading from the extract the
// tiles are built from`). An identity that cannot be read is unknown, and
// unknown refuses as a difference does.
//
// A JOURNEY ALTERNATIVE'S COST IS THE TIME IT ADDS OVER THE GENERAL ROUTE IT
// IS BUILT ON (`FR-008`, #7). Every leg carries the routing provider's
// estimate of its driving time, from the answer that passed the check, and an
// Alternative carries its Base beside it; cost.go holds the reading.
//
// What this package does not do yet, and where each lands:
//
//   - A run inside a marked area (#293). Crossings in transit trigger
//     detour searches, but a crossing itself is never admitted.
//   - A warned leg to a stop the system chose. `FR-129`'s
//     bound on the legs to a stop the system chose along a warned leg
//     (`RD-079` to `RD-083`, #271's AC8 to AC17) is not built, so such a leg
//     is refused wherever it crosses a marking beyond a run, the stricter
//     state.
//   - A warned leg whose run at a location the user entered is not admitted —
//     a leg that never leaves marked ways, or one crossing a marked area — is
//     refused rather than warned.
//   - Refusing a request with no destination (`FR-005`, #4). Request has no way
//     to omit one, so that refusal belongs to whatever decodes a request.
//   - Automatic zone selection and scoring.
//     Alternatives (#70) accepts eligible, priced stops on each checked
//     drive. A selector still needs to establish which stops qualify.
//   - Pricing the time spent at a stop by its access class
//     (`CalculationSpecification.md § Stop time`). AdditionalTime charges the
//     time a Stop carries (`FR-009`, #8) and refuses one carrying none; what
//     sets it is the stop model, which later stories own.
//   - Recommendation delivery over HTTP. Recommend (#50) enforces the
//     ceiling in the planner, before value comparisons or curation.
package planner

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ErrNotACoordinate is the error Plan wraps when a location of the request is
// not a coordinate, so a caller can tell a request it must refuse from a
// routing failure.
var ErrNotACoordinate = errors.New("not a coordinate")

// ErrReturnToOrigin is the error Plan returns for a request whose destination
// is its origin and which names no intermediate destination distinct from that
// location (`FR-012`): a journey with nowhere to drive out to.
var ErrReturnToOrigin = errors.New("the destination is the origin and no intermediate destination differs from it")

// ErrNoZoneCopy is the error Plan returns when the system holds no local copy
// of the zone set: `FR-033`'s one ground for planning no journey for lack of
// zone data. How the refusal is shown to a user is not decided anywhere yet.
var ErrNoZoneCopy = errors.New("no local copy of the zone set is held")

// ErrZoneCopyUnreadable identifies a snapshot read failure. The absence of a
// copy must be established by a successful read.
var ErrZoneCopyUnreadable = errors.New("the local zone snapshot could not be read")

// ErrAccessUnchecked is the error Plan wraps when a leg, or the journey, could
// not be checked against the access markings: the markings or the routing
// data's identity could not be read, the markings hold nothing, the provider
// answered a leg the check cannot read, or the check itself failed. A leg that
// was not checked is not produced (`FR-125`).
var ErrAccessUnchecked = errors.New("not checked against the access markings")

// ErrExtractMismatch is the error Plan wraps when the access markings and the
// routing data were not built from one extract, or either changed while the
// journey was planned.
var ErrExtractMismatch = errors.New("the access markings and the routing data are not from one extract")

// ErrNoRoute is the error a RoutingProvider wraps where it finds no route a car
// can drive between the two locations keeping off the places it was asked to
// avoid. It is a statement about the road network, and the only provider error
// a warned leg is produced on (`FR-129`); a provider that cannot say so wraps
// it nowhere, and its legs are refused where a warned leg would be.
var ErrNoRoute = errors.New("no route a car can drive keeps off the places to avoid")

// ErrCrossesMarking is the error a CrossingError matches: a leg ran along a
// way, passed a barrier or crossed an area the map data marks private or
// access-restricted (`FR-125`).
var ErrCrossesMarking = errors.New("the leg crosses an access marking")

// Point is a location on the Earth's surface in WGS 84 degrees.
//
// THE AXES ARE NAMED, NEVER POSITIONAL, for the reason `internal/corridor`'s
// Point gives: which axis is written first is a trap this project has shipped
// once, and a named field leaves no order to get wrong.
type Point struct {
	Latitude  float64
	Longitude float64
}

// Request carries the required locations and the user's additional-time limit.
type Request struct {
	Origin Point

	// Intermediates are the journey's intermediate destinations — its mandatory
	// waypoints — in the order the user entered them. There may be none.
	Intermediates []Point

	PlacedStops []PlacedStop

	Destination Point

	// Required at the user-facing boundary. Plan and GeneralRoutes also
	// serve callers that only need the road route.
	AdditionalTimeLimit TimeLimit
	MaximumWalk         WalkingLimit

	// AttributeOrder is the player's complete preference order, or nil when omitted.
	AttributeOrder []int16
}

// Journey is a planned journey.
type Journey struct {
	ordinary *warnedDrive
	// ZoneDataStale records the copy's currency when planning began (#35).
	ZoneDataStale      bool
	snapshotConfidence snapshotConfidence

	// Locations are the journey's required locations in the order they are
	// visited, including confirmed placements. LocationEnd distinguishes
	// these from intermediate destinations even at identical points.
	Locations []Point
	placed    []bool

	// Legs holds one leg per consecutive pair of Locations, in the same order.
	Legs []Leg
}

// Leg is the route between two consecutive locations of a journey, as it was
// checked against the access markings.
type Leg struct {
	// Shape is the leg's geometry: its edges' stretches joined, each sharing
	// its first point with the last point of the one before, so it is exactly
	// the geometry the check read. Its first and last vertices are where the
	// engine placed the leg's ends, which need not be the locations
	// themselves, and lie within the end tolerance of them (EndsWithin).
	Shape []Point

	// A later detour must preserve placements pinned by area avoidance.
	areaFrom, areaTo bool

	// Edges are the OpenStreetMap ways the leg runs along, in order.
	Edges []Edge

	// Duration is the time the routing provider estimates a car takes to drive
	// the leg: driving only, with no time spent stopping. It is the estimate of
	// the answer that passed the check — where the leg was asked for again,
	// the avoided answer's own, never that of an answer refused before it
	// (`Architecture.md § The route check`, "Only a built, checked leg's
	// figures count").
	Duration time.Duration

	// Warned says the leg is a warned leg (`FR-129`): both its ends are
	// locations the user entered, and every drivable connection between them
	// the provider was asked for crosses a marking beyond the run at either.
	// A client that does not read it draws a private crossing as a road the
	// driver may take.
	Warned bool

	// Marked names every marked stretch of a warned leg, in the order the leg
	// reaches them — each way it runs along and each barrier it passes that
	// the map data marks, the run's included (`FR-131`). It is nil on a leg
	// that is not warned.
	Marked []Marked

	// Unwarned legs may still cross an admitted run at an entered end.
	// Keep its observations private so review can detect a changed run.
	admitted []Crossing
}

// Marked is one marked stretch of a warned leg, located on the leg's shape so
// a client can draw it where it lies (`FR-131`).
type Marked struct {
	// Kind is "way" or "barrier"; OSMType and OSMID name the feature as
	// Crossing does.
	Kind    string
	OSMType string
	OSMID   int64

	// From and To index the leg's Shape, both included: Shape[From:To+1] is
	// the stretch. For a way it is the leg's travel along it; for a barrier,
	// the stretch of the edges found passing it within the barrier tolerance.
	From, To int

	// At is a barrier's position, the point the leg passes it at. It is the
	// zero Point for a way.
	At Point
}

// RouteOptions is a RoutingProvider that can return several car routes
// between two locations in one call. Each must meet Route's full contract.
// An error or an empty answer yields no routes.
type RouteOptions interface {
	RoutingProvider
	Routes(ctx context.Context, from, to Point) ([]Route, error)
}

// DiscoveryProvider can isolate the edge at the first exclusion point
// more precisely than ordinary routing. Use it only to discover paths.
// Access avoidance and all warning proofs use the ordinary provider.
type DiscoveryProvider interface {
	Discovery() RoutingProvider
}

// Route is a routing provider's answer for one car leg.
type Route struct {
	// Edges are the ways the route runs along, in order, as RoutingProvider
	// states them.
	Edges []Edge

	// Duration is the provider's estimate of the time a car takes to drive the
	// route, from the same answer as Edges. It is never negative; an answer
	// the provider holds no estimate for is an error, never a zero.
	Duration time.Duration
}

// Edge is one stretch of a car leg along one OpenStreetMap way.
type Edge struct {
	// WayID is the OpenStreetMap id of the way the stretch runs along.
	WayID int64

	// Shape is the stretch's geometry, at least two points long; a stretch
	// over a single point repeats it.
	Shape []Point
}

// RoutingProvider is what planning needs of a routing engine.
//
// It is declared here, by its consumer, as `internal/corridor` declares its
// half of `ZoneRepository`, so the adapter is substitutable and this package
// depends on no provider.
//
// THE TRAVEL MODE IS PART OF THE CONTRACT, NOT THE ADAPTER'S CHOICE. Every leg
// a journey has today is driven (`FR-006`), so Route answers for a car: an
// adapter that cannot obtain a route a car can drive returns an error, never a
// route by another mode. Stating it here is what binds every adapter to it,
// the openrouteservice one of `Architecture.md § D3` included. The
// park-and-walk leg `FR-006` excepts is a later story's, and it arrives as a
// method of its own rather than as a mode this one may switch to.
//
// A CAR LEG COMES AS THE WAYS IT RUNS ALONG (ADR-0008, § Consequences). The
// planner checks every leg against the access markings by its OpenStreetMap
// way ids and its shape, so Route returns the leg as its edges: every way it
// runs along, in order, each with its stretch of shape, the stretches joining
// end to start and covering the route end to end. A provider that cannot name
// the ways of a route cannot serve a car leg, and returns an error rather than
// a route without them; the openrouteservice adapter inherits the obligation.
// The provider is not trusted to keep off marked ways — it need not, and the
// Valhalla one does not — because the check is what keeps every leg off them.
//
// A ROUTE MAY BE ASKED TO KEEP OFF PLACES (#248, ADR-0008 D4). avoid lists
// points the check found an earlier answer crossing a marking at: a point on a
// marked way, a marked barrier's position, or a point on an edge intersecting
// a marked area. The last is a search hint only (#292). A provider routes around the
// roads at each where it can, and errs where it finds no route that does; it
// is never trusted to have kept off them, since the check reads every answer
// again. An empty avoid asks for the route a car is given with nothing
// avoided.
//
// WHERE IT FINDS NO ROUTE, IT SAYS SO WITH ErrNoRoute, AND ONLY THEN (#271).
// The error is what makes a leg between two locations the user entered a
// warned leg rather than a refused one (`FR-129`), and what keeps a marking
// on a warned leg as one nothing avoids (`FR-130`). A provider wraps it only
// where the engine has answered that no route keeps off the places; a
// timeout, an engine it could not reach, a limit on how many places it may be
// sent, or an answer it cannot read wraps it never, since none of them says
// anything of the roads. ErrNoRoute is believed only from a provider that is
// also Exclusions, and only where it names, at every place, no way but the
// ones that place was found on; see Exclusions.
//
// A CAR LEG COMES WITH ITS DRIVING TIME (`FR-008`, #7). The cost of a journey
// alternative is a difference of estimated durations, per
// `CalculationSpecification.md § Additional journey time`, whose driving half
// is the provider's, so Route returns the provider's estimate for the route it
// answers, from the same answer as its edges. A provider holding no estimate
// for a route returns an error, never a zero, which would price the leg as
// free.
type RoutingProvider interface {
	// Route returns a route a car can drive from one location to another,
	// kept off the places avoid lists, as the edges it runs along, at least
	// one, with the time a car is estimated to take along them.
	Route(ctx context.Context, from, to Point, avoid []Point) (Route, error)
}

// Exclusions identifies the roads a request would close. Before retrying
// a leg with an entered run, the planner checks that none of its required
// ways would be closed (#336). It also needs this mapping before reading
// ErrNoRoute as a statement about the markings (#271, #297). Both checks
// use the provider routing the leg.
//
// WHY IT IS NEEDED. A place to avoid is a point on a marked way or a marked
// barrier's position, and the provider keeps a route off the roads it maps
// the point to, not off the marking. Valhalla maps a point within its node
// snap tolerance of a junction to the junction, and keeps a route off every
// road there (`internal/valhalla`'s Excluded says where): a short edge of a
// marked way, or a gate a few metres from a junction, keeps a route off the
// public road through that junction too, and the engine's no-route answer is
// then no statement that nothing avoids the marking.
//
// So a no-route answer warns a leg, or keeps a marking on one (`FR-129`,
// `FR-130`), only where the provider names, for every place it was sent, the
// ways it keeps a route off there, and every one is a way the place was found
// on: the edge's way for a point on a marked way, and for a barrier a way of
// an edge the check found passing it. Anything else — a provider that is not
// Exclusions, one that fails, a place it names no way at, or a way the place
// was not found on — leaves the leg refused, the state it had before warned
// legs existed (`Architecture.md § Avoiding, not only refusing`).
type Exclusions interface {
	// Excluded returns, for each place in avoid and in its order, the
	// OpenStreetMap ids of the ways of every road the provider keeps a route
	// off for that place when avoid is sent to Route. An error means it could
	// not say, never that it keeps off nothing.
	Excluded(ctx context.Context, avoid []Point) ([][]int64, error)
}

// Crossing is one access marking a leg crosses.
type Crossing struct {
	// Edge is the index, in the leg's Edges, of the edge that crosses it,
	// which is where on the leg it lies: the run at a location the user
	// entered is told from transit by it.
	Edge int

	// Kind is "way", "barrier" or "area".
	Kind string

	// OSMType and OSMID name the feature: "w" for a way, "n" for a barrier's
	// node, "w" or "r" for an area.
	OSMType string
	OSMID   int64

	// At is a barrier's position. It is the zero Point for a way or an area,
	// whose position is the edge's stretch.
	At Point
}

func (c Crossing) String() string {
	if c.Kind == "barrier" {
		return fmt.Sprintf("%s %s%d at edge %d (%.7f, %.7f)", c.Kind, c.OSMType, c.OSMID, c.Edge, c.At.Latitude, c.At.Longitude)
	}

	return fmt.Sprintf("%s %s%d at edge %d", c.Kind, c.OSMType, c.OSMID, c.Edge)
}

// CrossingError is the refusal of a leg that crosses access markings. It names
// every marking that refused it and where on the leg each lies (#255 AC2): each
// one in transit, and each on a run the leg was not admitted along. Where the
// leg was asked for again avoiding them, it is the last answer checked.
type CrossingError struct {
	// Leg is the index of the refused leg in the journey.
	Leg int

	// Edges are the refused leg's edges, which Crossings index.
	Edges []Edge

	Crossings []Crossing

	// Avoided is how many times the leg was asked for again, avoiding what
	// the answer before it crossed, before it was refused.
	Avoided int
}

func (e *CrossingError) Error() string {
	names := make([]string, len(e.Crossings))
	for i, c := range e.Crossings {
		names[i] = c.String()
	}

	return fmt.Sprintf("leg %d crosses %d access marking(s), asked for again %d time(s): %s", e.Leg, len(e.Crossings), e.Avoided, strings.Join(names, "; "))
}

// Is reports a CrossingError as ErrCrossesMarking.
func (e *CrossingError) Is(target error) bool { return target == ErrCrossesMarking }

// AccessLoad identifies one publication of the access tables. The same
// extract can be published more than once (#266 AC3).
type AccessLoad struct {
	ID     int64
	SHA256 string
}

// AccessMarkings is what planning reads of the access-marking tables
// (`Architecture.md § The access-marking tables`). It is declared here, by its
// consumer; the PostGIS implementation is `internal/accessstore`.
type AccessMarkings interface {
	// CurrentLoad returns a unique publication ID and its extract SHA-256
	// together. Missing, incompatible or empty loads return an error.
	CurrentLoad(ctx context.Context) (AccessLoad, error)

	// Crossings returns every marking the edges cross: each marked way an edge
	// runs along, each marked barrier on an edge's way within the barrier
	// tolerance of its stretch, and each marked area a stretch intersects. An
	// error means the edges were not checked, never that they cross nothing.
	Crossings(ctx context.Context, edges []Edge) ([]Crossing, error)

	// Run measures a leg's run at a location the user entered (`FR-126`,
	// `Architecture.md § What the tables hold`). run is the leg's edges from
	// that location in the order travelled away from it — at a leg's far end,
	// its last edges reversed, each stretch reversed with them — every one
	// along a marked way; its first point is where the leg's shape meets the
	// location's way, and its last is where the leg meets an unmarked way.
	//
	// It returns the marked length the run travels and the least marked
	// length that joins its first point to an unmarked way, both measured the
	// same way along the geometry the tables hold, so that the run is
	// admitted exactly where the first is no more than the second. An error
	// wrapping ErrNoLeastRun means the least is undefined, or the run could
	// not be placed on the tables' geometry, and refuses the leg; any other
	// error means the run was not measured.
	Run(ctx context.Context, run []Edge) (RunMeasure, error)
}

// RunMeasure is what AccessMarkings.Run measures of a run.
type RunMeasure struct {
	// Marked is the marked length, in metres, the run travels.
	Marked float64

	// Least is the least marked length, in metres, that joins the run's first
	// point to an unmarked way.
	Least float64

	// LeastWays are the ways a least run travels along. A run longer than the
	// least is asked for again avoiding its other ways, and these never.
	LeastWays []int64

	// Entry identifies the OSM node at the start of the measured run.
	// Only a unique shared node can connect different marked ways.
	Entry int64

	// EntrySegment is the one-based segment on the first way for a
	// uniquely placed snap away from a junction. Exactly one of Entry
	// and EntrySegment must be positive. Neither means unverified.
	EntrySegment int

	// Exit is the node the run ends at, where it meets the unmarked way: an
	// exit of the run's last way. A marked barrier the first edge after the
	// run passes is the run's only where it is this node. Zero, which no
	// OpenStreetMap node is, admits no barrier.
	Exit int64
}

// ErrNoLeastRun is the error AccessMarkings.Run wraps where the least run is
// undefined — the location's way is not a marked way the tables hold, or no
// unmarked way is reachable from it over marked ways — or where the run cannot
// be placed on the tables' geometry. An undefined least run is no bound: the
// leg it would bound is refused, never read as unbounded
// (`Architecture.md § What the tables hold`).
var ErrNoLeastRun = errors.New("the run at the location has no least run to be held to")

// RoutingData reports which extract the routing engine's data was built from.
//
// How the service reads the tile set's identity is
// `DEPLOYMENT.md § The tile build` ("How the service reads it"): the engine's
// verbose status and the tile record beside its tiles, which
// `internal/valhalla`'s TileIdentity reads and the composition root registers
// (#249). An identity it cannot read is an error, and nothing is planned.
type RoutingData interface {
	// ExtractSHA256 returns the SHA-256 of the extract the routing data the
	// engine serves was built from, in lower-case hex, or an error where it
	// cannot be read.
	ExtractSHA256(ctx context.Context) (string, error)
}

// ZoneCopy reads presence and currency together, before planning (#33, #35).
type ZoneCopy interface {
	Snapshot(ctx context.Context) (ZoneSnapshot, error)
}

// ZoneSnapshot observes the committed copy on the store's clock. Held means
// at least one zone exists. A nil timestamp means no success is on record.
type ZoneSnapshot struct {
	Held                         bool
	ObservedAt                   time.Time
	FeedSuccess, FullSyncSuccess *time.Time
}

// ZoneAgeBounds configures both maximum ages from Architecture.md § Retrieving zones.
func ZoneAgeBounds(feed, fullSync time.Duration) Option {
	return func(p *Planner) error {
		if feed <= 0 || fullSync <= 0 {
			return errors.New("zone age bounds must both be positive")
		}

		p.feedBound, p.fullSyncBound = feed, fullSync
		return nil
	}
}

// After a clock rollback, a future stamp cannot establish currency.
// Equality at either bound still counts as current (RD-047, RD-050).
func (p *Planner) stale(s ZoneSnapshot) bool {
	within := func(success *time.Time, bound time.Duration) bool {
		if success == nil || bound <= 0 {
			return false
		}

		age := s.ObservedAt.Sub(*success)
		return age >= 0 && age <= bound
	}

	return !within(s.FeedSuccess, p.feedBound) || !within(s.FullSyncSuccess, p.fullSyncBound)
}

// Planner plans journeys through a RoutingProvider, from the zone copy a
// ZoneCopy reports, and checks every leg against AccessMarkings.
type Planner struct {
	routing RoutingProvider
	// Correlation only. Every route still goes through checkedLeg.
	resolveStop resolveStop
	zones       ZoneCopy
	markings    AccessMarkings
	data        RoutingData
	publication AccessLoad // nonzero only on a request's pinned copy

	feedBound, fullSyncBound time.Duration

	// avoidUpTo is how many times a refused leg is asked for again; zero
	// unless AvoidUpTo sets it.
	avoidUpTo int

	// endTolerance is how far, in metres, an answer's ends may lie from the
	// leg's locations; nil unless EndsWithin sets it, which refuses every
	// leg (ends.go).
	endTolerance *float64

	ceiling         CeilingMultiplier
	corridor        CorridorPolicy
	direct          DirectTolerance
	stopping        StoppingRoadPolicy
	promotionCap    int
	promotionOrigin string
}

// Option configures a Planner beyond what New requires.
type Option func(*Planner) error

// AvoidUpTo sets how many times a leg refused for crossing a marking is asked
// for again, avoiding what it crossed (ADR-0008 D4). Without it a refused leg
// is never asked for again, so every leg crossing a marking in transit is
// refused: the stricter state, which loses legs rather than serving any. The
// bound is the deployment's, taken from configuration with its origin
// (`config.LoadAccessAvoidance`), because no document gives it
// (`Architecture.md § What is not decided`). It trades lost legs against the
// engine calls a leg may cost, and no value of it lets a crossing leg through.
func AvoidUpTo(attempts int) Option {
	return func(p *Planner) error {
		if attempts < 0 {
			return fmt.Errorf("an avoidance bound of %d attempts is negative", attempts)
		}

		p.avoidUpTo = attempts

		return nil
	}
}

// New returns a Planner that routes through routing, plans only while zones
// reports a copy held, and produces only legs that markings finds crossing
// nothing, while markings and data report one extract. Every argument is
// required: a planner that could not ask would have to guess, and every guess
// fails one way or the other.
func New(routing RoutingProvider, zones ZoneCopy, markings AccessMarkings, data RoutingData, opts ...Option) (*Planner, error) {
	switch {
	case routing == nil:
		return nil, errors.New("no routing provider")
	case zones == nil:
		return nil, errors.New("no zone copy to plan from")
	case markings == nil:
		return nil, errors.New("no access markings to check legs against")
	case data == nil:
		return nil, errors.New("no identity of the routing data to check the access markings against")
	}

	p := &Planner{routing: routing, zones: zones, markings: markings, data: data}
	if resolver, ok := routing.(DrivingStopResolver); ok {
		p.resolveStop = resolver.ResolveDrivingStop
	}

	for _, opt := range opts {
		if err := opt(p); err != nil {
			return nil, err
		}
	}

	return p, nil
}

// Plan plans the journey req names. Every journey it returns begins at
// req.Origin, passes through req.Intermediates in the order they were entered,
// and ends at req.Destination, and no leg of it crosses an access marking but
// along the run at a location the user entered, or as a warned leg, which says
// so and names every marked stretch on it.
//
// A location that is not a coordinate is refused before the provider is asked,
// with an error wrapping ErrNotACoordinate, and a return to the origin naming
// no distinct intermediate destination with ErrReturnToOrigin; see
// returnsWithNowhereBetween. Where no zone copy is held, no
// journey is planned and the error is ErrNoZoneCopy; see requireZoneCopy. A
// journey the access markings cannot vouch for is refused with an error
// wrapping ErrAccessUnchecked or ErrExtractMismatch, and one with a leg
// crossing a marking with a *CrossingError. A journey whose mandatory
// waypoints are not the ones entered is never returned, and the error wraps
// ErrWaypointsNotPreserved.
func (p *Planner) Plan(ctx context.Context, req Request) (Journey, error) {
	journeys, err := p.plan(ctx, req, ordinaryRoute)
	if err != nil {
		return Journey{}, err
	}
	journey := journeys[0]
	if err := requireEnteredWaypoints(req, []Journey{journey}); err != nil {
		return Journey{}, err
	}
	return journey, nil
}

// GeneralRoutes generates the checked road baselines for a journey (FR-058).
// Comparing different shapes on the same roads requires the markings
// store to implement PathComparison. Plan and the HTTP endpoint still
// request just the ordinary route.
func (p *Planner) GeneralRoutes(ctx context.Context, req Request) ([]Journey, error) {
	return p.generalRoutes(ctx, req, generalRoads)
}

func (p *Planner) generalRoutes(ctx context.Context, req Request, mode planMode) ([]Journey, error) {
	journeys, err := p.plan(ctx, req, mode)
	if err != nil {
		return nil, err
	}
	for i := range journeys {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := requireEnteredWaypoints(req, journeys[i:i+1]); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return journeys, nil
}

type planMode int

const (
	ordinaryRoute planMode = iota
	generalRoads
	roadsForStops
)

func (p *Planner) plan(ctx context.Context, req Request, mode planMode) ([]Journey, error) {
	general := mode != ordinaryRoute
	visits, err := req.requiredVisits()
	if err != nil {
		return nil, err
	}
	locations := visits.Locations

	for i, loc := range locations {
		if !validPoint(loc) {
			return nil, fmt.Errorf("location %d of the request: %w", i, ErrNotACoordinate)
		}
	}

	if returnsWithNowhereBetween(req) {
		return nil, ErrReturnToOrigin
	}

	snapshot, err := p.requireZoneCopy(ctx)
	if err != nil {
		return nil, err
	}

	load, err := p.oneExtract(ctx)
	if err != nil {
		return nil, err
	}

	choices := make([][]Leg, len(locations)-1)
	access := make(entrances)
	pairs := make(map[[2]Point]*legEvidence)
	var shared map[[2]Point]legEnds
	if general && len(req.PlacedStops) > 0 {
		shared = visits.sharedChecks()
	}
	for i := range choices {
		pair := [2]Point{locations[i], locations[i+1]}
		var known *legEvidence
		if general {
			known = pairs[pair]
			if known == nil {
				known = &legEvidence{}
				pairs[pair] = known
			}
		}

		// Every location of a request is one the user entered (`RD-056`).
		ends := endsOf(visits.LocationEnd(i), visits.LocationEnd(i+1))
		if shared != nil {
			ends = shared[pair]
		}
		legs, err := p.checkedLeg(ctx, i, pair[0], pair[1], ends, access, known)
		if err != nil {
			return nil, err
		}
		if general {
			known.choices = legs
		} else {
			choices[i] = legs
		}
	}

	// A later visit may reveal a cleaner connection after an earlier
	// lookup failed. Use the final choices at every visit, in order.
	if general {
		for i := range choices {
			choices[i] = pairs[[2]Point{locations[i], locations[i+1]}].choices
			if len(choices[i]) == 0 {
				return nil, fmt.Errorf("leg %d: %w", i, ErrCrossesMarking)
			}
		}
	}

	// Native alternatives and discovery probes can choose a different gate.
	// Only ordinary planning establishes the comparison, before promotion
	// and inside the same publication checks. Clean roads need no reroute.
	if mode == roadsForStops {
		for _, legs := range choices {
			if !slices.ContainsFunc(legs, func(l Leg) bool { return l.Warned }) {
				continue
			}
			pinned := *p
			pinned.publication = load
			ordinary, err := pinned.Plan(ctx, req)
			if err != nil {
				return nil, err
			}
			visits.ordinary = &warnedDrive{load: load, route: selectionCopy(ordinary)}
			break
		}
	}

	// Read again before returning: a load or a tile build between the two
	// reads means the legs were checked against tables that may no longer
	// match the routing data.
	again, err := p.oneExtract(ctx)
	if err != nil {
		return nil, err
	}

	if again != load {
		return nil, fmt.Errorf("%w: the access load changed while the journey was planned", ErrExtractMismatch)
	}

	if general && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// A later search can pin an entrance after an earlier leg has already
	// been selected. Check the final choices, not just the first answer.
	for i, legs := range choices {
		from, to := visits.LocationEnd(i), visits.LocationEnd(i+1)
		for k := range legs {
			if err := access.hold(&legs[k], from, to); err != nil {
				return nil, fmt.Errorf("leg %d: %w", i, err)
			}
		}
	}
	visits.snapshotConfidence = snapshot.confidence()
	return assembleRoutes(ctx, visits, choices, p.stale(snapshot))
}

// LegEnd is one end of a leg told to the planner directly (PlanLeg).
type LegEnd struct {
	At Point

	// EnteredByUser says the end is a location the user entered — an origin,
	// a destination, an intermediate destination or a stopping position the
	// user chose (`RD-056`, `RD-061`). The zero value is a stopping position
	// the system chose, the stricter of the two: no run is admitted at it,
	// and no leg reaching it is warned (`RD-052`, `RD-068`).
	EnteredByUser bool

	// UserStop distinguishes a driver-placed stop from an ordinary entered
	// destination. It never grants permission to use a marked run.
	UserStop bool
}

func endsOf(from, to LegEnd) legEnds {
	return legEnds{
		fromEntered: from.EnteredByUser, toEntered: to.EnteredByUser,
		fromUserStop: from.UserStop, toUserStop: to.UserStop,
	}
}

// PlanLeg plans one driving leg between two ends, each told to the planner as
// a location the user entered or a stopping position the system chose. It is
// how a stopping position the system chose reaches the planner until the
// stories choosing one build their own way in (#256, #271's AC2), and it
// holds the leg to everything Plan holds a leg to: the zone copy's gate, one
// extract read before and after, and the check, run and avoidance of
// checkedLeg. A leg with an end the system chose that crosses a marking
// beyond a run is refused with a *CrossingError, warned or not.
func (p *Planner) PlanLeg(ctx context.Context, from, to LegEnd) (Leg, error) {
	for i, end := range []LegEnd{from, to} {
		if !validPoint(end.At) {
			return Leg{}, fmt.Errorf("end %d of the leg: %w", i, ErrNotACoordinate)
		}
	}

	if _, err := p.requireZoneCopy(ctx); err != nil {
		return Leg{}, err
	}

	load, err := p.oneExtract(ctx)
	if err != nil {
		return Leg{}, err
	}

	access := make(entrances)
	legs, err := p.checkedLeg(ctx, 0, from.At, to.At, endsOf(from, to), access, nil)
	if err != nil {
		return Leg{}, err
	}

	if err := access.hold(&legs[0], from, to); err != nil {
		return Leg{}, err
	}

	again, err := p.oneExtract(ctx)
	if err != nil {
		return Leg{}, err
	}

	if again != load {
		return Leg{}, fmt.Errorf("%w: the access load changed while the leg was planned", ErrExtractMismatch)
	}

	return legs[0], nil
}

// checkedLeg routes one leg and checks it against the access markings. It is
// the only caller of the routing provider, so every route the planner obtains
// is checked before it is used (#255 AC4), each answer to avoidance included:
// Both single and batched answers pass through read. Only an access
// avoidance request can supply evidence for a warned leg.
//
// An answer that crosses a marking in transit, or runs a run it is not
// admitted along, is asked for again up to avoidUpTo times, each time avoiding
// every place found so far, and the leg is refused where no answer passes. A
// provider that errs on a later ask — finding no route keeping off the places,
// or refusing as many as were sent — leaves the leg refused for the crossings
// of the last answer checked, unless the plan itself has ended, or unless it
// found no route (ErrNoRoute) between two locations the user entered, and
// said that it kept off no road but the ones the places were found on
// (noRouteShown), where the leg is warned instead (warnedLeg).
func (p *Planner) checkedLeg(ctx context.Context, i int, from, to Point, ends legEnds, access entrances, known *legEvidence) ([]Leg, error) {
	general := known != nil
	read := func(route Route, excluding bool) (answer, error) {
		if general && ctx.Err() != nil {
			return answer{}, ctx.Err()
		}
		a, err := p.read(ctx, i, route, from, to, ends)
		if err == nil {
			err = access.observe([2]Point{from, to}, &a, excluding)
		}
		if general && err == nil {
			known.observe(a)
		}
		return a, err
	}

	ask := func(routing RoutingProvider, avoid []Point) (answer, error) {
		if general && ctx.Err() != nil {
			return answer{}, ctx.Err()
		}
		var excluded [][]int64
		start, end := access[from].ways, access[to].ways
		if len(avoid) > 0 && (len(start) != 0 || len(end) != 0) {
			var err error
			excluded, err = excludedWays(ctx, routing, avoid)
			if ctx.Err() != nil {
				return answer{}, ctx.Err()
			}
			if err != nil {
				return answer{}, err
			}
			for _, ways := range excluded {
				if slices.ContainsFunc(ways, func(w int64) bool { return start[w] || end[w] }) {
					return answer{}, errUnproven
				}
			}
		}
		route, err := routing.Route(ctx, from, to, avoid)
		if general && ctx.Err() != nil {
			return answer{}, ctx.Err()
		}
		if err != nil {
			return answer{}, &routeFailure{err: err, excluded: excluded}
		}

		return read(route, len(avoid) > 0)
	}

	shown := func(av avoidance, failure *routeFailure) error {
		return noRouteShown(ctx, p.routing, av, failure.excluded)
	}
	via := provider{ask: func(avoid []Point) (answer, error) { return ask(p.routing, avoid) }, shown: shown}
	if !general {
		resolved, err := p.resolveLeg(ctx, i, ends, via, nil)
		if err != nil {
			return nil, err
		}
		return []Leg{resolved.leg()}, nil
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	discovery := p.routing
	if d, ok := p.routing.(DiscoveryProvider); ok {
		discovery = d.Discovery()
	}
	via.probe = func(points []Point) (answer, error) { return ask(discovery, points) }

	if options, ok := p.routing.(RouteOptions); ok {
		routes, err := options.Routes(ctx, from, to)
		if err != nil {
			return nil, fmt.Errorf("routing leg %d: %w", i, err)
		}
		if len(routes) == 0 {
			return nil, fmt.Errorf("leg %d is %w: provider returned no routes", i, ErrAccessUnchecked)
		}
		first := make([]answer, 0, len(routes))
		for n, route := range routes {
			// Native alternatives must preserve the same entrance as retries.
			a, err := read(route, n > 0)
			if errors.Is(err, errUnproven) {
				if n == 0 {
					return nil, fmt.Errorf("leg %d is %w: inconsistent entrance", i, ErrAccessUnchecked)
				}
				continue
			}
			if err != nil {
				return nil, err
			}
			first = append(first, a)
		}
		return p.generalLegs(ctx, i, ends, via, known, first)
	}

	a, err := via.ask(nil)
	if errors.Is(err, errUnproven) {
		return nil, fmt.Errorf("leg %d is %w: inconsistent entrance", i, ErrAccessUnchecked)
	}
	if err != nil {
		return nil, fmt.Errorf("routing leg %d: %w", i, err)
	}
	return p.generalLegs(ctx, i, ends, via, known, []answer{a})
}

// Start avoidance afresh for each answer. Discovery exclusions must never
// count toward the proof that a marked crossing cannot be avoided.
func (p *Planner) resolveLeg(ctx context.Context, i int, ends legEnds, via provider, first *answer) (answer, error) {
	var (
		avoid   avoidance
		refusal *CrossingError
		seen    []answer
	)

	for attempt := 0; ; attempt++ {
		var a answer
		var err error
		if attempt == 0 && first != nil {
			a = *first
		} else {
			a, err = via.ask(avoid.points)
		}

		var failed *routeFailure

		switch {
		case errors.As(err, &failed):
			if refusal == nil || ctx.Err() != nil {
				return answer{}, fmt.Errorf("routing leg %d: %w", i, failed.err)
			}

			refusal.Avoided = attempt

			if errors.Is(failed.err, ErrNoRoute) && ends.fromEntered && ends.toEntered {
				switch err := via.shown(avoid, failed); {
				case errors.Is(err, errUnproven):
					return answer{}, refusal
				case err != nil:
					return answer{}, fmt.Errorf("routing leg %d: %w", i, err)
				}

				return p.warnedLeg(ctx, via, seen, refusal)
			}

			return answer{}, refusal
		case errors.Is(err, errUnproven):
			if refusal == nil {
				// This leg's first answer conflicts with a previous leg.
				return answer{}, fmt.Errorf("leg %d is %w: inconsistent entrance", i, ErrAccessUnchecked)
			}
			if len(a.edges) != 0 { // the retry was sent, but lost an entrance
				refusal.Avoided = attempt
			}
			return answer{}, refusal
		case err != nil:
			return answer{}, err
		}

		// The leg carries this answer's estimate and no earlier one's: an
		// avoided leg may be slower than the answer it replaces, and the cost
		// and the ceiling read the leg that passed (`§ Avoiding, not only
		// refusing`).
		if len(a.refused) == 0 {
			return a, nil
		}

		seen = append(seen, a)
		refusal = &CrossingError{Leg: i, Edges: a.edges, Crossings: a.refused, Avoided: attempt}

		more := avoid.add(a.places)

		if attempt >= p.avoidUpTo || more == 0 {
			return answer{}, refusal
		}
	}
}

// provider is checkedLeg's way to the routing provider for one leg, handed to
// the search for a warned leg: ask for an answer the check has read, and
// shown for whether a no-route answer to a request may be believed.
// Only general routing sets probe, whose failures never reach shown.
type provider struct {
	ask   func(avoid []Point) (answer, error)
	shown func(av avoidance, failure *routeFailure) error
	probe func(avoid []Point) (answer, error)
}

// routeFailure is an error the routing provider returned, told apart from one
// the check returned, which never warns a leg.
type routeFailure struct {
	err      error
	excluded [][]int64 // actual exclusions checked before this request, if any
}

func (f *routeFailure) Error() string { return f.err.Error() }
func (f *routeFailure) Unwrap() error { return f.err }

// answer is one routing answer as the check read it.
type answer struct {
	edges     []Edge
	shape     []Point
	duration  time.Duration
	crossings []Crossing

	runs [2]accessRun

	// refused are the crossings refusing the answer, and places what to avoid
	// in a new one.
	refused []Crossing
	places  []place

	// runRefused prevents warning an answer with an inadmissible run
	// or one missing a known entrance.
	runRefused bool
}

// leg converts only a resolved answer. Remaining crossings require a warning.
func (a answer) leg() Leg {
	leg := Leg{Shape: a.shape, Edges: a.edges, Duration: a.duration}
	if len(a.refused) != 0 {
		leg.Warned = true
		leg.Marked = stretches(a)
	} else if len(a.crossings) != 0 {
		leg.admitted = slices.Clone(a.crossings)
	}
	return leg
}

// read checks one routing answer for the leg from one location to another.
// An error means the answer could not be held to the provider's contract or
// checked, or its ends lie beyond the end tolerance of the locations
// (endsHeld), and the leg is not served.
func (p *Planner) read(ctx context.Context, i int, route Route, from, to Point, ends legEnds) (answer, error) {
	// A negative estimate would subtract from every cost the leg enters, so
	// it is refused as an answer the provider's contract rules out.
	if route.Duration < 0 {
		return answer{}, fmt.Errorf("routing leg %d: the routing provider estimated a duration of %v", i, route.Duration)
	}

	edges := route.Edges

	shape, err := joinEdges(edges)
	if err != nil {
		return answer{}, fmt.Errorf("leg %d is %w: %w", i, ErrAccessUnchecked, err)
	}

	// Before the markings are read: the run at a location the user entered
	// is read from where the provider placed the leg's end (#250).
	if err := p.endsHeld(i, shape, from, to); err != nil {
		return answer{}, err
	}

	for _, gap := range []struct {
		stop    bool
		at, end Point
	}{
		{!ends.fromEntered || ends.fromUserStop, from, shape[0]},
		{!ends.toEntered || ends.toUserStop, to, shape[len(shape)-1]},
	} {
		if !gap.stop {
			continue
		}
		blocked, err := p.stopGapBlocked(ctx, gap.at, gap.end)
		if err != nil {
			return answer{}, err
		}
		if blocked {
			return answer{}, fmt.Errorf("leg %d: gap at stop: %w", i, ErrCrossesMarking)
		}
	}

	crossings, err := p.markings.Crossings(ctx, edges)
	if err != nil {
		return answer{}, fmt.Errorf("leg %d is %w: %w", i, ErrAccessUnchecked, err)
	}

	a := answer{edges: edges, shape: shape, duration: route.Duration, crossings: crossings}
	if err := p.checkRuns(ctx, &a, ends); err != nil {
		return answer{}, fmt.Errorf("leg %d is %w: %w", i, ErrAccessUnchecked, err)
	}
	return a, nil
}

// joinEdges holds a provider's edges to the contract RoutingProvider states and
// returns the leg's shape. Equality at a join is exact: both sides are the same
// point of one shape, so any difference is a stretch the check would not have
// read.
func joinEdges(edges []Edge) ([]Point, error) {
	if len(edges) == 0 {
		return nil, errors.New("the routing provider returned a route with no edges")
	}

	shape := make([]Point, 0, len(edges)+1)

	for i, e := range edges {
		if e.WayID <= 0 {
			return nil, fmt.Errorf("edge %d names the way id %d", i, e.WayID)
		}

		if len(e.Shape) < 2 {
			return nil, fmt.Errorf("edge %d has %d points, want at least two", i, len(e.Shape))
		}

		for _, pt := range e.Shape {
			if !validPoint(pt) {
				return nil, fmt.Errorf("edge %d holds a point that is not a coordinate", i)
			}
		}

		if i == 0 {
			shape = append(shape, e.Shape...)

			continue
		}

		if shape[len(shape)-1] != e.Shape[0] {
			return nil, fmt.Errorf("edge %d does not start where edge %d ends", i, i-1)
		}

		shape = append(shape, e.Shape[1:]...)
	}

	return shape, nil
}

// PinPublication binds a request's evidence to the current access load without
// changing the shared planner. Routing still checks the engine at every boundary.
func (p Planner) PinPublication(ctx context.Context) (*Planner, AccessLoad, error) {
	load, err := p.currentPublication(ctx)
	if err != nil {
		return nil, AccessLoad{}, err
	}
	p.publication = load
	return &p, load, nil
}

func (p *Planner) currentPublication(ctx context.Context) (AccessLoad, error) {
	load, err := p.markings.CurrentLoad(ctx)
	if err != nil {
		return AccessLoad{}, fmt.Errorf("%w: the access markings' extract is unknown: %w", ErrAccessUnchecked, err)
	}
	if load.ID <= 0 || load.SHA256 == "" {
		return AccessLoad{}, fmt.Errorf("%w: an extract's identity is empty", ErrAccessUnchecked)
	}
	if p.publication.ID != 0 && p.publication != load {
		return AccessLoad{}, fmt.Errorf("%w: the request's map publication changed", ErrExtractMismatch)
	}
	return load, nil
}

// oneExtract checks the tile digest and returns the access load observed at
// this boundary. Comparing both fields also catches a return to the same PBF.
func (p *Planner) oneExtract(ctx context.Context) (AccessLoad, error) {
	data, err := p.data.ExtractSHA256(ctx)
	if err != nil {
		return AccessLoad{}, fmt.Errorf("%w: the routing data's extract is unknown: %w", ErrAccessUnchecked, err)
	}

	load, err := p.currentPublication(ctx)
	if err != nil {
		return AccessLoad{}, err
	}

	if data == "" {
		return AccessLoad{}, fmt.Errorf("%w: an extract's identity is empty", ErrAccessUnchecked)
	}

	if data != load.SHA256 {
		return AccessLoad{}, fmt.Errorf("%w: the routing data is from %s and the access markings from %s", ErrExtractMismatch, data, load.SHA256)
	}

	return load, nil
}

// returnsWithNowhereBetween reports whether req names one location as both its
// origin and its destination and no intermediate destination distinct from it
// (`FR-012`): none at all, or only that location again. Two points are one
// location exactly where their coordinates are equal, as the package doc
// gives.
func returnsWithNowhereBetween(req Request) bool {
	if req.Origin != req.Destination {
		return false
	}

	for _, via := range req.Intermediates {
		if via != req.Origin {
			return false
		}
	}

	return true
}

// requireZoneCopy gates on presence alone (#33). Age affects only the result.
func (p *Planner) requireZoneCopy(ctx context.Context) (ZoneSnapshot, error) {
	snapshot, err := p.zones.Snapshot(ctx)
	if err != nil {
		return ZoneSnapshot{}, fmt.Errorf("%w: %w", ErrZoneCopyUnreadable, err)
	}

	if !snapshot.Held {
		return ZoneSnapshot{}, ErrNoZoneCopy
	}

	return snapshot, nil
}

// validPoint reports whether p is a coordinate.
func validPoint(p Point) bool {
	return within(p.Latitude, -90, 90) && within(p.Longitude, -180, 180)
}

// within reports whether v lies in [lo, hi]. NaN fails both comparisons, so it
// is never within anything.
func within(v, lo, hi float64) bool {
	return v >= lo && v <= hi
}
