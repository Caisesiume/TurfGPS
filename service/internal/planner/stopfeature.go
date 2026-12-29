package planner

// StopFeatureKind identifies positive map evidence under SPECIFICATION.md
// § What establishes a stopping position. OSM tag interpretation belongs
// to the feature source. An ordinary drivable way supplies no kind.
type StopFeatureKind uint8

const (
	MappedParking StopFeatureKind = iota + 1
	MappedLayBy
	MappedRestArea
	MappedServiceRoad
	MappedPermission // explicit permission to stop
)

// StopRestriction concerns the feature itself. A source must check for
// restrictions before returning NoRestrictionRecorded. Zero is unknown.
type StopRestriction uint8

const (
	NoRestrictionRecorded StopRestriction = iota + 1
	RestrictionRecorded
)

// StopFeature identifies the particular OSM object supporting a stop.
// Its presence makes no claim about legality at arrival.
type StopFeature struct {
	Kind        StopFeatureKind
	OSMType     string // n, w or r
	OSMID       int64
	Restriction StopRestriction
	// FR-143 checks named membership separately from the member's own keys.
	SiteChecked       bool
	NamedByMarkedSite bool
}

func (f StopFeature) identified() bool {
	if f.OSMID <= 0 || (f.OSMType != "n" && f.OSMType != "w" && f.OSMType != "r") {
		return false
	}
	switch f.Kind {
	case MappedParking, MappedLayBy, MappedRestArea, MappedServiceRoad, MappedPermission:
		return true
	}
	return false
}

// StoppingPosition binds checks and the estimate to a single mapped point.
type StoppingPosition struct {
	DrivingWayID int64 // known before correlation for a checked route vertex
	At           Point
	Feature      StopFeature
}
