# Recommendation timing

Run from the release root. Load the stopping maximum first. Both loaders read
[CalculationSpecification.md](../CalculationSpecification.md) from the release.
Its proposed manoeuvre timings and buffer remain uncalibrated.

Leave all six variables unset to disable timing. Setting any one requires all
six, a valid stopping policy and a readable, valid proposal table at startup.

| Variable | Required input |
| --- | --- |
| `TURFGPS_EXIT_AND_LOCK` | Positive Go duration for leaving and locking the car |
| `TURFGPS_UNLOCK_AND_ENTER` | Positive Go duration for unlocking and entering the car |
| `TURFGPS_CAR_TIMING_ORIGIN` | Nonblank reference to the source of both durations |
| `TURFGPS_WALKING_MPS` | Positive finite base speed in metres per second |
| `TURFGPS_WALKING_CALIBRATION` | Reviewed material and grade bands as specified below |
| `TURFGPS_WALKING_ORIGIN` | Nonblank reference covering the base speed and all reviewed bands |

Keep the review records with the deployment. Startup checks that references are
present. It cannot verify the measurements.

## Calibration rows

Separate rows with a semicolon. Each row has four fields in the order
`material:upper:down:up`. Use exact [clearance material labels](clearance.md).
Neither `unknown` nor `mixed` can be calibrated.

- For each material, start at zero with the same factor in both columns for flat ground.
- Add strictly increasing upper bounds on absolute grade as finite ratios
  (0.05 means 5%). Each row covers the entire interval above the previous bound
  through its own bound, inclusive at the upper end. Stop at the first gap in reviewed coverage.
- Supply both speed multipliers relative to the configured walking speed.
  Negative grades use `down` and positive grades use `up`. Both speeds must
  be positive and finite.

An unlisted material or grade beyond the last reviewed bound gives no segment
estimate in either direction. The planner evaluates the reversed profile separately.
Session setup must also supply the elevation provider's gradient threshold.
Calibration cannot grant access.

## Synthetic test fixture

These values exercise integration and have no deployment authority.

```sh
export TURFGPS_EXIT_AND_LOCK=3s
export TURFGPS_UNLOCK_AND_ENTER=5s
export TURFGPS_CAR_TIMING_ORIGIN=fixture
export TURFGPS_WALKING_MPS=2
export TURFGPS_WALKING_CALIBRATION='asphalt:0:1:1;asphalt:0.1:0.8:0.5'
export TURFGPS_WALKING_ORIGIN=fixture
```

On asphalt this fixture gives 1 m/s at +5% and 1.6 m/s at −5%.
