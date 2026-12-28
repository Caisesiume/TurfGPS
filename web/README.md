# TurfGPS journey review

Enter coordinates for the start, any intermediate destinations and the finish, then set the extra time in minutes. Choose **Use my attribute order**, review the ranks and select **Plan journey**. Walking limits are optional.

On mobile, an edge-to-edge map fills most of the screen. It shows one route at a time with every included zone numbered in visit order. Tap a marker or choose **Review zones** to step through the stops. Switch routes with the selector when alternatives are available. Legacy reports without map geometry show a stop list. The app never guesses a route from the stop coordinates.

**Review driving route** shows the drive alone. If the route crosses private property, inspect the marked crossings and warning. **Use this route** opens a separate confirmation step where you can go back or explicitly confirm the crossing. Confirmation never releases withheld stop recommendations.

## Optional street map

To enable street tiles, set `VITE_LOCAL_MAP_TILES=true` at build time and self-host XYZ tiles as `image/png` at `/tiles/{z}/{x}/{y}.png` on the app’s origin. Keep the [© OpenStreetMap contributors](https://www.openstreetmap.org/copyright) attribution visible and include any additional credits your tiles require.

[MapTiles.tsx](src/MapTiles.tsx) rejects redirects and uses no live third-party tile service. With tiles disabled (the default) or missing, the supplied route and markers remain visible on a plain background.
