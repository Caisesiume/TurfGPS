# Elevation sampling on Kungsgatan

Measured for [#425](https://github.com/Caisesiume/TurfGPS/issues/425) on 2026-12-26.
This is evidence for Architecture D6, not an access verdict or a VPS capacity test.

## What failed to line up

Valhalla 3.9.1 routed all six pairs of four points on Kungsgatan in
Göteborg both ways. Only three pairs retraced the same directed way and
vertex sequence in reverse. None matched all four requested endpoints
exactly. The four locations had offsets of 0.0211, 0.0253, 2.6233 and
10.7753 metres from their routed positions, measured with PostGIS geography.

These were street test points, not established stops or actual Turf zones.
The mapped-only check from #423 would withhold all six before pricing.
Keep both requested and actual positions. Where they differ, verify the
connection from the car and the final approach to the zone separately.
Do not bridge either by rounding or a blanket distance tolerance.

The twelve traces contained 219 vertex visits in just 16 source pixels.
111 of 207 adjacent pairs stayed in the same pixel. Equal samples in a
single pixel cannot establish a flat span. A complete profile also needs
evidence between vertices. A single grade can conceal a climb and descent.

The [GLO-30 public distribution](https://copernicus-dem-30m.s3.amazonaws.com/readme.html)
is a surface model. Trees, buildings and infrastructure can influence
heights. Pixel width changes by latitude. Missing tiles, ambiguous coverage,
a coarse cell or a roof height must never stand in for proof of a walkable
surface, a gate check or a calibrated gradient. Keep the source, grid and
publication identity with each observation.

## Measurements

One GitHub Actions Ubuntu 24.04 runner, one local tile and a disposable
PostGIS 17-3.6 container. All four lookups agreed at Float32 precision
on the same ordered batch of 219 vertices. Times below are milliseconds
per batch over 100 warm runs after one initial call per method. Storage is
the file size or total PostgreSQL relation size including its index and TOAST.

| Lookup | Bytes | Median | p95 |
|---|---:|---:|---:|
| godal v0.0.19 on the original GeoTIFF | 5,668,561 | 0.066 | 0.094 |
| Go ReadAt on prepared Float32 cells | 34,560,000 | 0.058 | 0.066 |
| PostGIS ST_Value for each vertex, one statement | 6,275,072 | 3.488 | 3.620 |
| Same table, one representative per pixel, one statement | 6,275,072 | 0.337 | 0.372 |

Try grouped PostGIS raster first. The service already uses PostgreSQL.
This avoids shipping GDAL in the runtime image and used less than a fifth
of the raw grid's disk space here. The database needs the raster extension.
Grouping included calculating cell identity from the known transform and
restoring visit order. Production must also resolve and validate the grid,
including tile edges, overlaps and missing data.

The first ungrouped database call took 47.15 ms. The grouped test ran
after it on the same connection. No cold-cache comparison was made.
The batch reuses one small area, with no concurrent load, no route building
in the timing, no complete profile sampling and no cross-tile lookups.
This does not establish a memory budget, full-country disk use, or a
production latency target. Measure those before enabling recommendations.

## Reproduction

See the [disposable CI run](https://github.com/Caisesiume/TurfGPS/actions/runs/51963547038/job/160662043351)
and the [experiment commit](https://github.com/Caisesiume/TurfGPS/tree/409d1e2daab6a6f07696b50980c8e404cb028a19).
The commit retains the full Go probe and temporary workflow for reproduction
without adding a download or GDAL dependency to ordinary builds.

In an isolated Ubuntu CI runner use that commit's Valhalla job, including
the temporary measurement step on a pull request. The job builds the pinned
tiles from the committed extract. The probe pairs westEnd, alongTheStreet
indices 0 and 3, and eastEnd. It uses the [N57 E011 tile](https://copernicus-dem-30m.s3.amazonaws.com/Copernicus_DSM_COG_10_N57_00_E011_00_DEM/Copernicus_DSM_COG_10_N57_00_E011_00_DEM.tif)
with SHA-256 `04cc37917e97648ef45f822971db8ca496ebbb1563f7d2ab10b695a35523bec3`.
The native grid is 2400 by 3600. GDAL writes the raw comparison file,
raster2pgsql loads 128 by 128 blocks and a convex-hull index, and the Go
probe checks sample equality on every iteration. Run only on a disposable
database. No elevation data is redistributed here.

## Independent ground surveys

RD-104 requires independent ground evidence before a walking grade can
affect time or exclude a path. `elevation.OpenSurvey(path, digest, load)`
reads a small, reviewed file once. It has no network or raster dependency.
The [live recommendation service](../DEPLOYMENT.md) opens a configured
survey with the current publication's other evidence. TurfGPS bundles
no production survey.

The operator must verify the field records, units, common vertical datum,
map match and coverage of the **entire** directed stretch at a single
grade. Omit a stretch if the interior is unknown or the grade changes.
Do not convert raster pixels, routing estimates or isolated endpoint
measurements to survey records. Retain the reviewed source and pin the
file's lowercase SHA-256 separately. A checksum establishes identity.
It cannot establish how the measurements were made.

Use unquoted tab-separated fields with LF line endings. The final LF is
optional. The reader limits a file to 4 MiB and each line to 1024 bytes.

1. Header fields in order are `ground-grade-v1`, current access load ID,
   lowercase extract SHA-256 and vertical datum identifier.
2. Each subsequent line holds a positive OSM way ID, start latitude,
   start longitude, end latitude, end longitude, start height in metres,
   end height in metres and the field record identifier. Include at least
   one stretch. The datum and record identifiers start with an ASCII
   letter or digit and permit up to 127 more letters, digits or `._:/-`.
3. Use WGS84 degrees matching the exact routed vertices. Write IDs as
   decimal integers without leading zeros. Use the shortest fixed-point
   decimal representation that round-trips to the float64 value
   (`strconv.FormatFloat(v, 'f', -1, 64)`). Zero and negative heights are valid.

Duplicate directed stretches and conflicting heights at the same vertex
on the same way invalidate the file. Validation treats both spellings
of the antimeridian and all longitudes at each pole as the same location.
It rejects zero-length stretches. Lookups still require the exact original
coordinates. Recheck the survey after any new
map publication, including a reload of the same extract. Missing and
reverse-only records leave grades unknown. The adapter reports the file
digest, line and field record ID for each match. It supplies no evidence
about surfaces, structures, barriers, connectivity or permission. Even
complete survey coverage alone cannot establish a price.

## Real ground coverage (#437)

An offline probe measured the proximity of classified returns to mapped
footways near Zürich on 2026-12-26. It reads a local projected LAS or LAZ
tile with metre units and a small, trusted OSM XML extract. The original
run kept class 2 returns, excluding withheld and synthetic points. It divided
each directed pair of adjacent nodes into equal intervals of at most one
metre and counts observations within the chosen lateral radius. Each
interval includes its start. The last also includes its end. These are
diagnostic settings only.

| Radius | Empty intervals of 659 | Stretches with gaps of 80 |
|---|---:|---:|
| 0.25 m | 43 | 13 |
| 0.50 m | 36 | 9 |
| 1.00 m | 27 | 7 |

At 0.50 m, way 1196136438 from node 11099988883 to 11099988882 had
returns near both ends but empty intervals 3 through 9 of 12 (zero-based).
The coordinate transformation itself reports 1 m accuracy. Wider strips
can include adjacent ground under a bridge or beyond a wall. Points may
contribute to multiple stretches. The count cannot verify a path, its
grade, its clearance or the cause of a gap. These are mapped ways, not
validated walking routes. The tool emits no survey records.

### Reproduction

* Source © Federal Office of Topography swisstopo,
  [swissSURFACE3D](https://www.swisstopo.admin.ch/en/height-model-swisssurface3d),
  [2024 tile 2683-1247](https://data.geo.admin.ch/ch.swisstopo.swisssurface3d/swisssurface3d_2024_2683-1247/swisssurface3d_2024_2683-1247_2056_5728.copc.laz),
  LV95 (EPSG:2056), LN02. The default probe uses XY only.
* Geometry © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright)
  from this [small bounding box](https://api.openstreetmap.org/api/0.6/map?bbox=8.5396,47.3751,8.5409,47.3759) with
  `highway=footway`. The XML snapshot had SHA-256
  `b53ee4b6c8cfa117afe322953a06d1d492331510b72550c74efe9ab1154d9b32`.
  Live map content and response metadata can change. Keep the local XML
  for repeat comparisons. Neither dataset is redistributed here.

Use an isolated Python environment on the local builder (tested with
Python 3.14.5). Save the downloads as `tile.laz` and `map.osm`.
Use a small area within one tile. For other sources verify that the
provider uses class 2 for ground. Memory scales with points inside the
extract envelope. Keep these dependencies off the server.

```sh
python -m pip install -r tools/elevation/requirements.txt
python -B -m unittest discover -s tools/elevation
python tools/elevation/coverage_probe.py tile.laz 4e63984de2bd70632b6ddebd3a06de581b7edcb361d3ca14e0956746e5af546e map.osm --radius 0.5
```

### Separating approaches and decks (#569)

The Zürich table records the original ground-only run. Results can differ
on extracts with bridges. For the B4 and P4 checks in [swarm.plan](../../swarm.plan),
inspect both approaches and the deck separately. The offline probe keeps
class 2 for ordinary footways and unqualified `bridge=no`. For `bridge=yes`
it uses only an explicitly selected deck class. Withheld and synthetic
returns are excluded from both sets. Duplicate or malformed bridge tags,
unsupported values, qualifiers alone, and `bridge=no` with bridge qualifiers
leave the surface unknown. A `man_made=bridge` outline cannot identify a deck.

Verify the classification against the exact product and edition of the
local tile. Supply both options together or omit both. For example, only
for a matching Lantmäteriet *Laser data Download, forest* level 3 product,
the [class table on page 4](https://www2.lantmateriet.se/globalassets/geodata/geodataprodukter/hojddata/e_pb_laserdata_nedladdning_skog.pdf#page=4)
gives class 17. Append `--bridge-class 17 --bridge-product "Lantmäteriet Laser data Download, forest level 3, e_pb_laserdata_nedladdning_skog.pdf p.4"`
to the command for that tile. Never assume this mapping for the Swiss tile.
The report records the supplied class and reference alongside the digests.
The probe checks the class fits the LAS point format and rejects class 2
for decks. It cannot verify the operator's product reference.

Without a mapping, deck rows have `return_class` and `empty` set to `null`,
as do rows with unknown surface. Their bins count toward `bins` and
`unknown_bins` only. Gap totals cover measured rows. An empty list means
every bin had a nearby return, while a list of all indices means none did.

The mixed-class LAS and XML in the tests are synthetic fixtures. They
provide no field observations for Brunnsparksbron (way 44500665). Even
complete proximity counts cannot establish a survey or grade under RD-104,
route permission, a verified crossing or clearance under #533.

### Vertical observations by bin (#533)

Verify the Z unit and datum against the tile documentation before supplying
both vertical options. The horizontal CRS alone cannot establish either.
The probe records the operator's declarations as `vertical_unit` and
`vertical_datum`. It reads scaled LAS Z directly without transforming the
datum. Omit both options to keep the original coverage report.

For the local 2024 Zürich tile above, use a separate OSM extract covering
Mühlesteg (way 136124105) and approaches 1058617358 and 136124106.
The [swisstopo class table for eastern Switzerland from 2024](https://www.swisstopo.admin.ch/de/hoehenmodell-swisssurface3d)
identifies class 17 as deck and 2 as ground. Use the
[Mühlesteg extract](https://api.openstreetmap.org/api/0.6/map?bbox=8.5416,47.37513,8.54434,47.37588)
as `map.osm` (© [OpenStreetMap contributors](https://www.openstreetmap.org/copyright)).
The 2026-12-31 XML had SHA-256
`6f0bd130baca93436744bd1ae3c06d107a0f10b460f3374ee49b24adce284955`.
The live extract can change.

```sh
python -B tools/elevation/coverage_probe.py tile.laz 4e63984de2bd70632b6ddebd3a06de581b7edcb361d3ca14e0956746e5af546e map.osm --radius 0.5 \
  --bridge-class 17 --bridge-product "swisstopo swissSURFACE3D 2024 Eastern Switzerland" \
  --vertical-unit m --vertical-datum LN02
```

Each row's `vertical_bins` follows the directed bin order used by `empty`.
An `observed` bin reports the eligible return count and `min_m`, `median_m`
and `max_m` in metres. A `gap` has count 0. An `unknown` bin has a null count
because no class could be selected. Both have null Z statistics. A measured
zero remains zero. These observations describe nearby returns only. They
cannot establish walking surface elevations, grades or bridge clearance.

On the four contiguous east-to-west spans, a separate calculation with
the same coordinate transformation reproduced all 96 interval counts
and their height statistics at 0.5 m radius. The transformation reports
1 m accuracy.

| Way and span | Selected returns | Observed intervals |
|---|---:|---:|
| 1058617358 · east approach | 30 ground | 2/2 |
| 136124105 · deck | 1,622 deck | 75/75 |
| 136124106 · 1493666300 → 4192226421 | 47 ground | 3/6 |
| 136124106 · 4192226421 → 5679622609 | 257 ground | 13/13 |

The deck's interval medians ranged from 407.08 to 408.29 m LN02.
The first three intervals west of the deck lacked ground returns.
Nearby deck returns cannot fill those gaps. The two datasets may differ
in date and alignment. The result gives no evidence about Göteborg.
