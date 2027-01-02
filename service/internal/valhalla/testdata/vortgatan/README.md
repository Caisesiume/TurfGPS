# Vörtgatan at Mölndalsvägen, Göteborg

The [source relation](https://www.openstreetmap.org/relation/15458403)
records a `no_u_turn` from way 343291186 along 1142125065 to 1142125064.
The same final turn has different history when the driver enters from
343291189 or starts on the intermediate way. Compare the engine decisions
on the same directed edges. A pair of independently successful legs would
lose the history at the join.

The six roads in `turn.osm` are the highway ways meeting the two junctions
in the following [Overpass](https://overpass-api.de/api/interpreter)
response, including their nodes and the restriction. The response records
the OSM base time 2027-01-02T13:07:36Z. The query can return different
bytes later.

```overpass
[out:xml][timeout:20];
node(id:302399565,3501601671)->.n;
way(bn.n)["highway"]->.arms;
(.arms;node(w.arms);rel(bw.arms)["type"="restriction"];);
out body;
```

**© OpenStreetMap contributors.** [Attribution and licence](https://www.openstreetmap.org/copyright).
The map extract is available under the
[Open Database License 1.0](https://opendatacommons.org/licenses/odbl/1-0/).
The repository code licence does not cover this data.

The Valhalla job checks the response digest and member references, then
builds separate tiles stamped from the converted PBF. It runs the native
probe offline with the `vortgatan` argument. These clipped streets test
one mapped restriction. They cannot establish all possible approaches,
current road rules, a parking permission or a stop recommendation.
