import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import january from '../../service/internal/syncstore/testdata/basarzone-2025-01-04.json'
import august from '../../service/internal/syncstore/testdata/basarzone-2026-08-03.json'
import { fetchJourney, type Journey } from './journey'
import JourneyReview from './JourneyReview'
import RouteMap from './RouteMap'
import { parse } from './StopReview'
import useStopEditor, { stoppingNotice } from './useStopEditor'

afterEach(() => {
  cleanup()
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

function point(latitude: number, longitude: number) {
  return { latitude, longitude }
}

// © OpenStreetMap contributors, ODbL 1.0. See service/internal/valhalla/testdata/README.md.
// Göteborg PBF way 158620067, nodes 265785599 through 124097723 in source order.
// Road geometry only. The journey envelope below is a UI fixture, not an engine drive.
const road = [
  point(57.7026059, 11.9675016), point(57.7025973, 11.9676471),
  point(57.7025672, 11.9679214), point(57.7025586, 11.9682037),
  point(57.7025748, 11.9684136), point(57.7026019, 11.9685423),
  point(57.7026249, 11.9686137), point(57.7026818, 11.9687947),
]
const origin = road[0]!
const destination = point(august.latitude, august.longitude)

function Review({ journey }: { journey: Journey }) {
  const editor = useStopEditor({ input: { origin, destination }, minutes: '1' })
  return <JourneyReview journey={journey} editor={editor} />
}

function pixels(label: string) {
  return screen.getByLabelText(label).getAttribute('points')!.split(' ').map(pair => pair.split(',').map(Number))
}

// Independent north-up controls for the 320 × 280 viewBox. Basargatan spans
// 196 px from the junction to the requested longitude. The crossing spans 164 px
// in latitude. At 57.7° N a degree east spans about 0.534 degrees north.
const xy = (x: number, y: number) => [expect.closeTo(x, 1), expect.closeTo(y, 1)]

test.each([false, true])('BasarZone as a historical destination stays southeast of the road (tiles %s)', async tiled => {
  vi.stubEnv('VITE_LOCAL_MAP_TILES', String(tiled))
  for (const snapshot of [january, august]) {
    expect(snapshot).toMatchObject({ id: 372, name: 'BasarZone', latitude: 57.702533, longitude: 11.969041 })
  }
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    if (url.endsWith('/journeys')) return Response.json({
      locations: [origin, destination], legs: [{ shape: road, warned: false }], zone_data_stale: true,
    })
    if (url.endsWith('/stopping-notice')) return Response.json({ uncertain: true })
    return new Response(null, { status: 404 })
  }))
  const journey = await fetchJourney({ origin, destination }, new AbortController().signal, '1')
  render(<Review journey={journey} />)
  screen.getByRole('heading', { name: 'Driving route without recommended stops' })
  const line = pixels('Leg 1')
  expect(line).toHaveLength(8)
  expect(line[0]).toEqual(xy(62, 140.36))
  expect(line[3]).toEqual(xy(151.39, 151.63))
  expect(line.at(-1)).toEqual(xy(226.64, 122.27))
  fireEvent.click(screen.getByRole('button', { name: 'Place stop' }))
  const map = screen.getByRole('img', { name: /Tap to preview/ })
  const end = map.querySelectorAll('circle[r="8"]')[1]!
  const [clientX, clientY] = ['cx', 'cy'].map(key => Number(end.getAttribute(key)))
  expect([clientX, clientY]).toEqual(xy(258, 157.73))
  const tap = { pointerId: 1, clientX, clientY }
  fireEvent.pointerDown(map, tap)
  fireEvent.pointerUp(map, tap)
  screen.getByText('57.702533, 11.969041')
  await screen.findByText(stoppingNotice)
  const leader = map.querySelector('line[stroke-dasharray]')!
  expect(['x1', 'y1'].map(key => Number(leader.getAttribute(key)))).toEqual(xy(258, 157.73))
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(screen.queryByLabelText('Stop preview')).toBeNull()
  expect(pixels('Leg 1')).toEqual(line)
})

test('the paired Basargatan walk cannot certify the missing 22.15 m to BasarZone', () => {
  // basar_walk_integration_test.go, CI job 164743468529. Both directions
  // match the road rounded to polyline6. Isolate the far gap from start rounding.
  const outbound = road.map(p => point(+p.latitude.toFixed(6), +p.longitude.toFixed(6)))
  const zone = { id: august.id, name: august.name, ...destination, stop: outbound[0]! }
  function read(walk?: unknown) {
    const map = { legs: [{ shape: road }], zones: [{ ...zone, walk }] }
    return parse(JSON.stringify({
      routes: [[{ zone: zone.id, notices: [stoppingNotice] }]], candidateLimitNotice: '',
      routeInfo: [{ stretch: false, zoneDataStale: true, map }],
    }), 'service')
  }
  // Only inspect the historical anchor in isolation. Never offer the junction.
  const zones = read().routeInfo![0]!.map!.zones
  expect(zones).toEqual([zone])
  const journey = { locations: [origin, destination], legs: [{ shape: road, warned: false }], zone_data_stale: true }
  const { container } = render(<RouteMap journey={journey} zones={zones} />)
  const pin = container.querySelector('[data-zone-id="372"]')!
  // The numbered marker shifts the whole view 14 px left to clear zoom.
  expect(pixels('Leg 1').at(-1)).toEqual(xy(212.64, 122.27))
  expect(['cx', 'cy'].map(key => Number(pin.getAttribute(key)))).toEqual(xy(244, 157.73))
  expect(screen.queryByLabelText(/Walk to zone/)).toBeNull()
  expect(() => read({ outbound, return: [...outbound].reverse() })).toThrow()
})

test('Brunnsparksbron walk crosses the deck northwest once and retains both approaches', () => {
  // Rendering control only. No Turf association, driving leg or offered visit.
  // bridge_walk_integration_test.go, CI 52801448131. The /route directions
  // end on the same pair of nodes. The north snap is 1916846205, not 565429964.
  const outbound = [
    point(57.706747, 11.968826), point(57.706848, 11.968910), point(57.706915, 11.968966),
    point(57.706924, 11.968963), point(57.707034, 11.968900), point(57.707050, 11.968892),
  ]
  const stop = outbound[0]!
  const walk = { outbound, return: [...outbound].reverse() }
  const control = { id: 44500665, name: 'Brunnsparksbron (OSM way)', stop, ...outbound.at(-1)!, walk }
  const journey = { locations: [stop], legs: [], zone_data_stale: true }
  const { container } = render(<RouteMap journey={journey} zones={[control]} />)
  const label = 'Walk to zone 1 and back'
  expect(screen.getAllByLabelText(label)).toHaveLength(1)
  expect(pixels(label)).toEqual([
    xy(139.76, 222), xy(164.05, 167.33), xy(180.24, 131.07),
    xy(179.37, 126.20), xy(161.16, 66.66), xy(158.84, 58),
  ])
  const pin = container.querySelector('[data-zone-id="44500665"]')!
  expect(['cx', 'cy'].map(key => Number(pin.getAttribute(key)))).toEqual(pixels(label).at(-1))
})
