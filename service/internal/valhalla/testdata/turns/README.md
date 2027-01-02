# Direct car turns at Göteborg node 314759192

Run in the pinned Valhalla 3.9.1 image with the same unpacked tiles as
the #617 replay. Build with `--mjolnir-keep-osm-node-ids true`. The runner
checks the extract and supplies its nonzero decimal tile stamp.

```sh
/tmp/probe /data/valhalla.json "$TURFGPS_TEST_TILE_STAMP"
```

Only the local tile directory is read from the configuration. The probe
checks each tile stamp and limits this fixture to 64 tiles and 500,000
directed edges. These are test bounds. Missing or ambiguous arms, other
hierarchies at the turn, unsupported access or history, and unexpected
decisions fail before any result rows are emitted.

The TSV records directed GraphIds in this build. The incoming edge starts
at 11268027481 on way 1298044815 or at the footway crossing 1773701550
on way 1157945285. The latter is the last edge of the second approach.
Both exits must start at the incoming graph node. The independent PBF
check in ../../parking_turn_integration_test.go pins the source arms and
relation 2911511. Only 1298044815 to 220168920 should have Allowed false
and the simple restriction bit set. The other three must have Allowed
true, including both turns to 28638795. Restricted checks complex
restrictions and must be false for all four.

## Engine references

Valhalla 3.9.1 resolves to
[bafb69902220615a48307d5c790fb6c943802ba4](https://github.com/valhalla/valhalla/tree/bafb69902220615a48307d5c790fb6c943802ba4).
At that revision inspect these source locations on upgrade.

- src/mjolnir/graphbuilder.cc 565–594 and src/thor/triplegbuilder.cc
  1487–1499 store and orient endpoint IDs.
- src/sif/autocost.cc 694–716 parses default auto options and creates
  the costing. Lines 326–333 check candidate access and 401–432 evaluate
  forward turns including the predecessor restriction mask.
- src/thor/unidirectional_astar.cc 806–858 and valhalla/sif/edgelabel.h
  68–101 explain the origin state. Use the full incoming edge with no
  earlier history, traffic or date. Only the base EdgeLabel fields are
  needed for these predicates.
- src/thor/unidirectional_astar.cc 235–246 and valhalla/sif/dynamiccost.h
  576–645 give the forward checks. Record both predicates separately
  even where the search short-circuits.

This experiment tests one local expansion per pair. It cannot certify
regional state closure, earlier history, public access, stop eligibility
or a parking deduction. Its output is never an expansions-v1 input.
