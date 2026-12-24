package planner

import "github.com/Caisesiume/TurfGPS/service/internal/corridor"

// AccessClass is one terminal outcome of access classification (FR-067).
// The zero value leaves access uncertain.
type AccessClass uint8

const (
	AccessUncertain AccessClass = iota
	AccessDirectRoad
	AccessParkAndWalk
	AccessExcluded
)

// ClassifiedCandidate pairs a promoted zone with its result on this road.
// OnRouteStops still owns eligibility and supplies priced stops.
type ClassifiedCandidate struct {
	zone  corridor.Zone
	class AccessClass
}

// Zone returns a copy so callers cannot change the promotion's type metadata.
func (c ClassifiedCandidate) Zone() corridor.Zone {
	z := c.zone
	if z.TypeID != nil {
		z.TypeID = new(*z.TypeID)
	}
	return z
}

func (c ClassifiedCandidate) Class() AccessClass { return c.class }

// ClassifyAccess assigns one class per promoted zone in selection order.
// The caller supplies the outcomes for this road by zone ID (FR-068 onward).
// Missing and unrecognized outcomes both leave access uncertain.
func (p Promotion) ClassifyAccess(byZone map[int32]AccessClass) []ClassifiedCandidate {
	out := make([]ClassifiedCandidate, len(p.Zones))
	for i, zone := range p.Zones {
		class := byZone[zone.ID]
		switch class {
		case AccessDirectRoad, AccessParkAndWalk, AccessUncertain, AccessExcluded:
		default:
			class = AccessUncertain
		}
		out[i] = ClassifiedCandidate{zone: zone, class: class}
	}
	return out
}
