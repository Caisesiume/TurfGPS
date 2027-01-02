# Göteborg mobile basemap

Build a small XYZ background for route and zone review. The routing fixture filters out water and is unsuitable for a basemap. Use the complete geometry returned by [the preview query](goteborg.overpassql), including water relation members. Keep this data separate from routing and access evidence.

Run from the repository root with the web project's Node version. The first two commands install the renderer and fetch the public city sample. Reuse the saved response for subsequent renders. The tests and renderer run offline.

```sh
npm ci --prefix tools/map-preview --ignore-scripts --no-audit --no-fund
curl --fail --create-dirs --data-urlencode "data@tools/map-preview/goteborg.overpassql" -o data/preview/goteborg.json https://overpass-api.de/api/interpreter
npm test --prefix tools/map-preview
npm ci --prefix web
VITE_LOCAL_MAP_TILES=true npm run build --prefix web
node tools/map-preview/render.mjs data/preview/goteborg.json web/dist/tiles
npm run preview --prefix web -- --host 127.0.0.1
```

On PowerShell use `curl.exe` and set `$env:VITE_LOCAL_MAP_TILES='true'` before the build. Rerender after each web build. The output goes to the ignored preview directory. Open a checked journey near Stora Nygatan. Verify that Vallgraven appears in blue beside the route, bridges cross the water, and roads, private stripes and numbered markers remain legible.

Coverage is central Göteborg at native zooms 13–18. Projected coordinates and street labels share a single frame per zoom. At zooms 17 and 18, the renderer rasterizes the frame in overlapping strips before splitting them into XYZ tiles. Closer views show more detail at screen scale without increasing source accuracy. Local fonts affect street labels.

The sample draws inland water surfaces, islands and linear waterways. Some tiles in the sample show only land. Successful tile loading alone does not establish feature coverage. The renderer does not reconstruct coastlines, infer water from roads or change route eligibility. Outside the sample, missing tiles leave the normal plain map background. For wider coverage supply self-hosted tiles with water already rendered, as described in [the web guide](../../web/README.md#optional-street-map).

Map data © [OpenStreetMap contributors](https://www.openstreetmap.org/copyright), under the [ODbL](https://opendatacommons.org/licenses/odbl/1-0/). Keep attribution on the map. Do not commit the downloaded database or rendered tiles.
