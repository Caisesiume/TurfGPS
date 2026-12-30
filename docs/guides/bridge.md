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
