package planner

import (
	"context"
	"errors"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// Manoeuvre describes how the driver stops at the checked position.
// A classifier must supply the context. Proximity cannot establish it.
type Manoeuvre uint8

const (
	ParkingOrRest Manoeuvre = iota + 1
	Roadside
	ViaIntersection
)

type roadsideTiming struct {
	upTo *big.Rat
	stop StopComponents
}

type manoeuvres struct {
	parking, intersection StopComponents
	roadside              []roadsideTiming
}

var errTimings = errors.New("invalid or incomplete proposed manoeuvre timings")

// ProposedStopTimings uses the release's uncalibrated modelling table.
// Car exit and entry are separate deployment inputs with no defaults.
// A measured provider may replace this callback without changing admission.
func ProposedStopTimings(spec string, policy StoppingRoadPolicy, exit, entry time.Duration, origin string) (StopTimings, error) {
	if policy.maximum == nil || exit <= 0 || entry <= 0 || strings.TrimSpace(origin) == "" {
		return nil, errTimings
	}
	table, err := readManoeuvres(spec)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, _ corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (StopComponents, error) {
		if err := ctx.Err(); err != nil {
			return StopComponents{}, err
		}
		if !policy.admits(road) || road.WayID != pos.DrivingWayID {
			return StopComponents{}, errors.New("timings require the admitted stopping road")
		}
		var stop StopComponents
		switch road.Manoeuvre {
		case ParkingOrRest:
			stop = table.parking
		case ViaIntersection:
			stop = table.intersection
		case Roadside:
			speed := positiveDecimal(road.EstablishedLimitKPH)
			for _, row := range table.roadside {
				if speed.Cmp(row.upTo) <= 0 {
					stop = row.stop
					break
				}
			}
		}
		if stop.Slowdown == 0 {
			return StopComponents{}, errors.New("missing timing context for stopping road")
		}
		switch class {
		case AccessParkAndWalk:
			stop.ParkAndWalk = &WalkComponents{ExitAndLock: exit, UnlockAndEnter: entry}
		case AccessDirectRoad:
		default:
			return StopComponents{}, errors.New("cannot price unclassified access")
		}
		return stop, nil
	}, nil
}

// CalculationSpecification.md § Proposed placeholder timings. Keep speeds,
// allowances and estimates in that file alone. Reject unrecognized rows.
func readManoeuvres(spec string) (manoeuvres, error) {
	const heading = "\n### Proposed placeholder timings\n"
	doc := "\n" + strings.ReplaceAll(spec, "\r\n", "\n")
	if strings.Count(doc, heading) != 1 {
		return manoeuvres{}, errTimings
	}
	_, section, _ := strings.Cut(doc, heading)
	section, _, _ = strings.Cut(section, "\n##")
	buffers := regexp.MustCompile(`(?m)^A further \*\*([0-9]+)-second buffer\*\* applies per stop`).FindAllStringSubmatch(section, -1)
	if len(buffers) != 1 {
		return manoeuvres{}, errTimings
	}
	buffer, err := time.ParseDuration(buffers[0][1] + "s")
	if err != nil || buffer <= 0 {
		return manoeuvres{}, errTimings
	}
	const header = "| Stopping context | Slow down and stop | Rejoin and accelerate |\n"
	if strings.Count(section, header) != 1 {
		return manoeuvres{}, errTimings
	}
	_, body, _ := strings.Cut(section, header)
	body, _, _ = strings.Cut(body, "\n\n")
	separator, rows, ok := strings.Cut(body, "\n")
	if !ok || !regexp.MustCompile("^[|](-{3,}[|]){3}$").MatchString(separator) {
		return manoeuvres{}, errTimings
	}
	pattern := regexp.MustCompile(`^\| (.+?) \| ([0-9]+) s \| ([0-9]+) s \|$`)
	speeds := regexp.MustCompile("^(?:Urban roadside, ([0-9]+)–|Regional roadside, )([0-9]+) km/h$")
	var out manoeuvres
	for line := range strings.SplitSeq(rows, "\n") {
		row := pattern.FindStringSubmatch(line)
		if row == nil {
			return manoeuvres{}, errTimings
		}
		slow, e1 := time.ParseDuration(row[2] + "s")
		rejoin, e2 := time.ParseDuration(row[3] + "s")
		if e1 != nil || e2 != nil || slow <= 0 || rejoin <= 0 {
			return manoeuvres{}, errTimings
		}
		stop := StopComponents{Slowdown: slow, Rejoin: rejoin, Buffer: buffer}
		switch row[1] {
		case "Parking area or rest area":
			if out.parking.Slowdown != 0 {
				return manoeuvres{}, errTimings
			}
			out.parking = stop
		case "Exit and re-entry via intersection":
			if out.intersection.Slowdown != 0 {
				return manoeuvres{}, errTimings
			}
			out.intersection = stop
		default:
			match := speeds.FindStringSubmatch(row[1])
			if match == nil {
				return manoeuvres{}, errTimings
			}
			speed := positiveDecimal(match[2])
			n := len(out.roadside)
			if speed == nil || (n == 0) != (match[1] != "") {
				return manoeuvres{}, errTimings
			}
			if n == 0 {
				if lower := positiveDecimal(match[1]); lower == nil || lower.Cmp(speed) > 0 {
					return manoeuvres{}, errTimings
				}
			} else if speed.Cmp(out.roadside[n-1].upTo) <= 0 {
				return manoeuvres{}, errTimings
			}
			out.roadside = append(out.roadside, roadsideTiming{speed, stop})
		}
	}
	bound := positiveDecimal(stoppingBound(spec))
	if out.parking.Slowdown == 0 || out.intersection.Slowdown == 0 || len(out.roadside) == 0 || bound == nil || out.roadside[len(out.roadside)-1].upTo.Cmp(bound) != 0 {
		return manoeuvres{}, errTimings
	}
	return out, nil
}
