package planner

import (
	"fmt"
	"math"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/ownership"
)

// StopComponents holds the resolved timings for a single-zone stop under
// CalculationSpecification.md § Stop time. Slowdown includes stopping or
// parking. Buffer is the configured per-stop allowance. Each duration in
// the selected model must be positive.
type StopComponents struct {
	Slowdown, Rejoin, Buffer time.Duration
	ParkAndWalk              *WalkComponents // nil for direct road access
}

// WalkComponents covers leaving the car, the entire walk back to the same
// car via the zone, and getting back in. ExitAndLock refers to the car.
type WalkComponents struct {
	ExitAndLock, RoundTrip, UnlockAndEnter time.Duration
}

// PriceStop builds the Stop charged by Alternative.AdditionalTime (#8).
// The caller supplies the resolved position, the session's LoadPlayer result
// and the journey's RegionLord result. The player contributes takeover
// time only. The zone's subsequent lock is excluded (FR-027, #32).
func PriceStop(at Point, zone int32, c StopComponents, player *ownership.Player, regionLord bool) (Stop, error) {
	return priceComponents(at, zone, c, takeoverTime(player, regionLord), false)
}

// A classification base omits walking. Only a validated profile supplies it.
func priceComponents(at Point, zone int32, c StopComponents, total time.Duration, base bool) (Stop, error) {
	parts := []time.Duration{c.Slowdown, c.Rejoin, c.Buffer}
	if w := c.ParkAndWalk; w != nil {
		parts = append(parts, w.ExitAndLock, w.UnlockAndEnter)
		if !base {
			parts = append(parts, w.RoundTrip)
		} else if w.RoundTrip != 0 {
			return Stop{}, fmt.Errorf("zone %d: base already includes walking", zone)
		}
	}

	for _, d := range parts {
		if d <= 0 || d > math.MaxInt64-total {
			return Stop{}, fmt.Errorf("zone %d: invalid stop component %v with %v already charged", zone, d, total)
		}
		total += d
	}

	access := AccessDirectRoad
	if c.ParkAndWalk != nil && !base {
		access = AccessParkAndWalk
	}
	return Stop{At: at, Zone: zone, Time: total, access: access}, nil
}

// CalculationSpecification.md § Rank-to-takeover-time table. Generated in
// milliseconds from 30 − 0.2 × rank seconds, checked 2026-12-20 against
// https://wiki.turfgame.com/en/wiki/Takeover_time (including the lord bonus).
// Recheck on rank changes. Turf's “New apps, new ranks” (2026-09-08,
// https://turfgame.com/, checked 2026-12-20) keeps the last entry for 61–65.
var baseTakeoverMS = [...]int{
	30000, 29800, 29600, 29400, 29200, 29000, 28800, 28600, 28400, 28200,
	28000, 27800, 27600, 27400, 27200, 27000, 26800, 26600, 26400, 26200,
	26000, 25800, 25600, 25400, 25200, 25000, 24800, 24600, 24400, 24200,
	24000, 23800, 23600, 23400, 23200, 23000, 22800, 22600, 22400, 22200,
	22000, 21800, 21600, 21400, 21200, 21000, 20800, 20600, 20400, 20200,
	20000, 19800, 19600, 19400, 19200, 19000, 18800, 18600, 18400, 18200,
	18000,
}

const (
	highestPublishedRank = 65
	regionLordBonus      = 5 * time.Second
)

func takeoverTime(player *ownership.Player, regionLord bool) time.Duration {
	const top = len(baseTakeoverMS) - 1
	// § Default when rank is unknown uses the midpoint of the linear
	// table (its mean), without a bonus. Rank zero is a known rank.
	if player == nil || player.Rank == nil || *player.Rank < 0 || *player.Rank > highestPublishedRank {
		return time.Duration(baseTakeoverMS[top/2]) * time.Millisecond
	}

	base := time.Duration(baseTakeoverMS[min(*player.Rank, top)]) * time.Millisecond
	if regionLord {
		return base - regionLordBonus
	}
	return base
}
