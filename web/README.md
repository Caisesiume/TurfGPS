# TurfGPS journey review

Enter coordinates for the start, any intermediate destinations and the finish, then set the extra time in minutes. Choose **Use my attribute order**, review the ranks and select **Plan journey**. Walking limits are optional.

On mobile, an edge-to-edge map fills most of the screen. It shows one complete route at a time. Arrows along the blue drive line show travel direction. Teal numbers identify every included zone in visit order. Tap a marker or choose **Review zones** to see a zone’s full name and car stop. Several zones can share a stop. A zone away from the road is shown at its own location. The map does not show walking directions.

When alternatives are available, tap the route number to compare zone counts, extra time, time limits and warnings. Choose a route to show it on the map, or close the comparison to keep the current route and zone. Legacy reports without map geometry show a stop list. The app never guesses a route from the stop coordinates.

**Review driving route** shows the drive alone. The map key labels private crossings **Private property**. The drive line changes to a muted blue-violet with fine diagonal stripes at the same width, even on tiny stretches or during selection. There are no rings or crossing icons. Where only a barrier point is supplied, a short stroke follows the road through bends for up to six screen pixels each way from that point. The rest of the segment keeps its usual colour unless independently marked.

Before you confirm a warned route, the map shows the crossings alongside this warning.

> This route includes private property. Please reconsider this route.

**Use this route** opens a separate confirmation step where you can go back or explicitly confirm the crossing. Confirmation never releases withheld stop recommendations.

## Ask for another zone

On an editable route, select a zone and choose **Suggest another**. This removes the zone and tries to add a checked replacement within the time ceiling. If none fits, the route has one fewer zone. The drive and other visits stay fixed. Compare routes first, as the first change keeps only the selected route.

Rejected zones stay excluded during review. **Undo** restores the last selection and its exclusions. Uncertain reserves are unavailable. A suggestion never confirms access or places a stop for you.

The browser requests review automatically. If a route has no editable session, you can still view the report.

The server keeps unconfirmed reviews in memory only. By default, you have 30 minutes from the start of review or your last successful edit, including **Undo**. If the review expires or the service restarts, plan again. There is no saved draft.

## Place or move your own stop

Choose **Place stop** on either map. Tap the map to preview a point, or tap a numbered zone to use its car stop. With a keyboard, pan the focused map and press Enter to preview its centre. Choose the visit order if there are other stops. **Confirm access and add stop** sends the point for a new driving route. **Cancel** keeps your previous route. Select **Your stop** and **Move stop** to change the point and confirm it again.

On the zones map, confirming a new or moved stop recalculates the suggested zones and extra time with the same preferences and destinations. Check the refreshed alternatives and look for your pin. If the change cannot be applied, Cancel returns to the previous route. On the driving map, confirming a stop replans the drive. Private crossings still require a separate confirmation. Back to edit clears placed stops.

On either mobile map, each new preview sends just the selected coordinates to `POST /stopping-notice`. This check runs before confirmation, without routing or changing your plan. The browser omits credentials and the referrer, skips caching and refuses redirects.

If the parking area itself has a restriction, you’ll see **We’re unsure whether you can stop here.** This applies anywhere in the area, even on your first tap away from a marker. If the check times out or the answer can’t be verified, you’ll see the same notice. You can still confirm the stop, and the notice stays visible after confirmation.

Moving checks the new point again. Outside the area, a verified negative answer clears only the area warning. Independent warnings at the new point, including shared parking node warnings, still apply. The check never grants permission to stop or makes a location eligible for automatic selection.

## Optional street map

For the [local Göteborg preview](../tools/map-preview/README.md), build the background with water geometry included. The routing test extract alone has no waterways. The preview draws rivers, canals, ponds and lakes below bridges, route markings and zones.

To enable street tiles, set `VITE_LOCAL_MAP_TILES=true` at build time and self-host XYZ tiles as `image/png` at `/tiles/{z}/{x}/{y}.png` on the app’s origin. Keep the [© OpenStreetMap contributors](https://www.openstreetmap.org/copyright) attribution visible and include any additional credits your tiles require.

[MapTiles.tsx](src/MapTiles.tsx) rejects redirects and uses no live third-party tile service. The default plain map shows the route and markers without a coverage warning. With tiles enabled, a footer below the pan area always reserves space for attribution and a coverage notice. It shows **Map incomplete** for visible gaps or **Map unavailable** if all visible tiles failed. The route and markers remain usable.

Confirmed gaps appear even while other tiles are pending. Each tile has five seconds to load and decode before falling back or reporting failure. At zoom 17 or 18 a loaded parent down to zoom 16 counts as coverage. This checks only whether the visible tiles display. The native zoom 13–18 city sample cannot establish regional coverage, feature completeness or route safety.
