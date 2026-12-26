# Attribute ranking for live recommendations

Each live `POST /recommendations` request supplies `attribute_order` as a JSON array of integer attribute IDs, most valuable first. Include each of 3, 6, 8, 9, 13, 14, 15, 16, 21, 22 and 23 exactly once. There is no default order. See [Attribute preference](../SPECIFICATION.md#attribute-preference).

The server operator supplies all three settings together.

| Environment variable | Required value |
| --- | --- |
| `TURFGPS_RANKING_WEIGHTS` | 11 comma-separated finite numbers for ranks 1 through 11, strictly decreasing and all above the ordinary value |
| `TURFGPS_RANKING_ORDINARY` | A finite positive value for a zone without an attribute |
| `TURFGPS_RANKING_ORIGIN` | A nonblank reference identifying where both the weights and ordinary value came from |

The [proposed curve](../CalculationSpecification.md#proposed-rank-to-weight-curve) is a proposal. If adopting it, set the values explicitly and cite the source revision in the origin.

Omit all three settings to leave ranking unconfigured. Partial, blank or invalid settings fail configuration loading. The sample workflow and `/journeys` do not require these settings.

Load the curve once with `config.LoadRanking`. Call `ranking.For(order)` for every live search. Reject an invalid order without reusing any previous ranking. Only the server supplies the weights, ordinary value and origin.
