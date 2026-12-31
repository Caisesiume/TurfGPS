# Check a walked bridge against an offline extract

For B4 in `swarm.plan`, run each direction separately from `service/`.
Use the [walk plan TSV](stops.md#check-a-planned-direct-link-or-walk-offline)
and the independently recorded load ID and complete PBF digest.

```sh
GOPROXY=off go run ./cmd/turfgps obstacle-inventory -bridge-plan walk.tsv \
  -load-id "$LOAD_ID" -expected-sha256 "$PBF_SHA256" ./map.osm.pbf
```

Require exit zero and the final digest trailer. The `topology_match` row
binds the exact plan bytes to the supplied load ID and scanned PBF digest.
Each directed span must match adjacent nodes on its named way, with shared
node IDs at joins. Equal coordinates alone cannot connect different nodes.
This check supports one complete `bridge=yes` way in either direction,
with at least one approach span on each side (bridge absent or `no`).
Missing references and repeated coordinates within a named way fail the scan.
Run regional and review audits separately.

The Göteborg Brunnsparksbron control uses three spans on 1179958576,
deck 44500665 from node 565429970 to 1552927795, then two spans on
139212861. Reverse all six for the return control. The local extract
supplies mapped topology. The simulated site IDs and checked-in test
fixture provide no field verification. Check access, stop suitability,
terrain, barriers, direction restrictions and cost independently.

## What the pinned replay checks

`TestBrunnsparksbronRoundTrip` uses the Göteborg test extract, Valhalla
tiles and PostGIS load with the same digest. The full routes cover five
movements each way. Both end or begin at the polyline6 representation
of 1916846205. Separate outbound and return fixture records supply
1916846205 → 565429964 and 565429964 → 1916846205 on 139212861.
The planner checks the complete paths before pricing. No straight-line
estimate fills the gap.

The six-span control requests the synthetic stop at the polyline6
position of 10959273407 (57.706747, 11.968826). The original request
uses the PBF latitude 57.7067467. Its fixture explicitly covers the
extra south precision join each way, giving seven measured segments
per direction. The shorter 10959273409 to 1916846205 control retains
its three routed movements and two precision joins each way.

PostGIS measures the ordered segments in both directions. The parking
site, road connection, clearances, uniform surfaces, one-metre deck
rise, walking speeds and base price are synthetic. None establishes
field access, clearance, elevation or travel time. The offline
`TestBrunnsparksbronProfileFixture` also substitutes constructed
responses and invented distances. It cannot verify the engine or PostGIS.
