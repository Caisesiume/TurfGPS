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
There is no production survey bundled with TurfGPS and the service does
not yet activate this adapter.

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
