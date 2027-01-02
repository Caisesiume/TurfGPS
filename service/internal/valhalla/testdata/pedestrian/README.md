# Native pedestrian evidence for #276

The Valhalla job runs this after building turn-probe and before starting
the service. It compiles in disposable executable tmpfs using that image's
compiler and flags, with no network and read-only source and tile mounts.
The workflow pins the Göteborg PBF digest and Valhalla 3.9.1. The binary
checks the supplied nonzero build stamp on every tile. Run the workflow's
pedestrian step against the same unpacked tiles with graph OSM IDs retained.

## Independent inputs

The six route points come from junctionRoute in
../../walk_partition_integration_test.go (#625). Its tagged test checks
both real responses against this geometry. The probe indexes both walks
in outbound order and reads the two opposing arms independently.

In the committed PBF, way 1204688092 is a paving-stone footway.
Its first six node references and their latitude/longitude in 1e-7 degrees
are osm and source in probe.cc. To verify, inspect the way and those node
records in the workflow's osmium OPL output. The three graph vertices are
11165165724 (also service way 1204688091), 11165165723 (also footway
1204688083) and 11165165681 (also footway 1204688085). The other three
identities come only from the PBF sequence. The tiles retain endpoint IDs.

## What the assertions test

Each directed edge must be unique by way and ordered endpoints, share the
middle graph node, have its actual opposite and reproduce the predicted
ordered shape. GraphIds are build-local. Inspect Valhalla 3.9.1
(bafb69902220615a48307d5c790fb6c943802ba4), src/mjolnir/graphbuilder.cc,
valhalla/mjolnir/osmdata.h and valhalla/midgard/encoded.h. NodeInfo retains
seven decimals. For the first latitude OSMWayNodeShape decodes the offset
and encode7 scales to 57698276.49999999 before rounding. The predicted
tile latitude is 57.698276 versus route 57.698277. Both longitudes are
11.950520. The displaced #625 trace instead has longitude 11.950521.
All five other tile vertices are expected to equal the route exactly.
CI prints each comparison before checking it. Metres are local projection (#625)
diagnostics only and never determine equality.

Default pedestrian costing checks every graph node and edge, full-edge
seconds and costs, and one forward expansion in each direction using the
real incoming edge as origin. See src/sif/pedestriancost.cc and
valhalla/sif/dynamiccost.h. There is no earlier history, date or traffic.
Edge costs omit transition time. This checks a candidate chain and cannot
identify the router's hidden path uniquely or certify public access.

## Approaches still open

The junction request equals the PBF node but differs from the route by
about 0.056 m. The historical target for WadlingsAnde 176645 differs from
the last route vertex by about 1.27 m and from the PBF endpoint too.
The probe counts exact node hits and exact planar point-on-segment hits
on all moving non-shortcut directed tile shapes, including continuations
past the core. It expects only the junction to hit a graph node and neither
request to lie on a stored span. No point is moved or joined across
a gap. Even a matching node does not prove a continuous approach along
the displayed geometry. Neither approach, terrain, obstacles, stopping
permission nor eligibility is resolved. No output feeds the planner.
