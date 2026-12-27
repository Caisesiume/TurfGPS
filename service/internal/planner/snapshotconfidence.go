package planner

import "time"

// NFR-002 records only the order supported by the two freshness observations.
type snapshotConfidence struct {
	feedAge, fullSyncAge time.Duration
	known                bool
}

func (s ZoneSnapshot) confidence() snapshotConfidence {
	if s.FeedSuccess == nil || s.FullSyncSuccess == nil {
		return snapshotConfidence{}
	}
	feed := s.ObservedAt.Sub(*s.FeedSuccess)
	full := s.ObservedAt.Sub(*s.FullSyncSuccess)
	return snapshotConfidence{feedAge: feed, fullSyncAge: full, known: feed >= 0 && full >= 0}
}

// LowerSnapshotConfidenceThan compares otherwise identical recommendations.
// Neither an unknown age nor a trade between fresher and older inputs establishes an order.
func (a Alternative) LowerSnapshotConfidenceThan(other Alternative) bool {
	x, y := a.Journey.snapshotConfidence, other.Journey.snapshotConfidence
	return x.known && y.known &&
		x != y && x.feedAge >= y.feedAge && x.fullSyncAge >= y.fullSyncAge
}
