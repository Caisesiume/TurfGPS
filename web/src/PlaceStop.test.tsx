import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { apiBaseUrl } from './api'
import type { Point } from './journey'
import LiveJourney from './LiveJourney'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const origin = { latitude: 57, longitude: 11 }
const destination = { latitude: 57, longitude: 11.04 }
const car = { latitude: 57, longitude: 11.0123456 }
const notice = 'We’re unsure whether you can stop here.'
const confirm = 'Confirm access and add stop'
const own = /^Your stop 1\b/
const zone = 'Zone 1, Beacon'
const drive = 'Review driving route'
const inputs = { origin, destination, additional_time_seconds: 150 }

function recommendation(notices: string[]) {
  // Neither the off-road zone nor the snapped route vertex is the chosen car point.
  const snapped = { ...car, longitude: 11.012346 }
  return Response.json({
    candidateLimitNotice: '',
    routes: [[{ zone: 102, notices }]],
    routeInfo: [{
      stretch: false, zoneDataStale: false, additionalTimeSeconds: '120',
      map: {
        legs: [{ shape: [origin, snapped] }, { shape: [snapped, destination] }],
        zones: [{ id: 102, name: 'Beacon', latitude: 57.0005, longitude: 11.013, stop: car }],
      },
    }],
  })
}

// These responses place at most one stop on the final leg. Echo its
// exact coordinates, including the floating-point result of a map tap.
function journey(at?: Point, warned = false, via: Point[] = []) {
  const locations = [origin, ...via, ...(at ? [at] : []), destination]
  return Response.json({
    locations, zone_data_stale: false, placed_stop_indices: at ? [via.length + 1] : undefined,
    legs: locations.slice(1).map((end, i) => ({
      shape: [locations[i], end], warned: warned && i === 0,
      marked: warned && i === 0 ? [{ kind: 'way', osm_type: 'w', osm_id: 7, from: 0, to: 1 }] : undefined,
    })),
  })
}

function click(name: string | RegExp) {
  fireEvent.click(screen.getByRole('button', { name }))
}

function edit(name: string, value: string) {
  fireEvent.change(screen.getByLabelText(name), { target: { value } })
}

function setup() {
  const post = vi.fn<typeof fetch>(async (_, init) => journey(JSON.parse(String(init?.body)).placed_stops?.[0]?.at))
  vi.stubGlobal('fetch', post)
  render(<LiveJourney />)
  for (const [label, point] of [['Origin', origin], ['Destination', destination]] as const) {
    edit(label + ' latitude', String(point.latitude))
    edit(label + ' longitude', String(point.longitude))
  }
  edit('Extra time in minutes', '2,5')
  return post
}

function placement(post: ReturnType<typeof setup>, count: number) {
  expect(post).toHaveBeenCalledTimes(count)
  expect(post).toHaveBeenLastCalledWith(apiBaseUrl + '/journeys', expect.objectContaining({ method: 'POST' }))
  const body = JSON.parse(String(post.mock.lastCall?.[1]?.body))
  const at: Point = body.placed_stops[0].at
  expect(body).toEqual({ ...inputs, placed_stops: [{ after: 0, at, access_confirmed_at: at }] })
  return at
}

function centre() {
  fireEvent.keyDown(screen.getByRole('img', { name: /^Driving route/ }), { key: 'Enter' })
}

test.each([true, false])('places the car point independently of zone review (uncertain = %s)', async uncertain => {
  const post = setup()
  post.mockResolvedValueOnce(recommendation(uncertain ? [notice] : []))
  fireEvent.click(screen.getByLabelText('Use my attribute order'))
  click('Plan journey')
  await screen.findByRole('button', { name: zone })
  click(zone)
  screen.getByRole('heading', { name: 'Beacon' })
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  expect(post).toHaveBeenCalledTimes(1)
  click('Overview')
  click('Place stop')
  click(zone)
  expect(screen.queryByText(notice) !== null).toBe(uncertain)
  expect(post).toHaveBeenCalledTimes(1)
  click('Cancel')
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  screen.getByRole('button', { name: 'Review zones' })
  click('Place stop')
  click(zone)
  expect(post).toHaveBeenCalledTimes(1)
  click(confirm)
  expect(placement(post, 2)).toEqual(car)
  await screen.findByRole('button', { name: own })
  expect(screen.queryByText(notice) !== null).toBe(uncertain)
  click(own)
  expect(screen.queryByText(notice) !== null).toBe(uncertain)
  click('Move stop')
  centre()
  expect(post).toHaveBeenCalledTimes(2)
  click(confirm)
  expect(placement(post, 3).longitude).toBeCloseTo(11.02, 8)
  await screen.findByRole('button', { name: own })
  expect(screen.queryByText(notice)).toBeNull()
})

test('Enter picks the centre and a tap moves only the selected stop after fresh confirmation', async () => {
  const post = setup()
  click(drive)
  await screen.findByRole('img', { name: /^Driving route/ })
  click('Place stop')
  centre()
  expect(post).toHaveBeenCalledTimes(1)
  click(confirm)
  const first = placement(post, 2)
  expect(first.latitude).toBeCloseTo(57, 8)
  expect(first.longitude).toBeCloseTo(11.02, 8)
  await screen.findByRole('button', { name: own })
  click(own)
  click('Move stop')
  click('Fit route')
  const map = screen.getByRole('img', { name: /^Driving route/ })
  const tap = { pointerId: 1, isPrimary: true, button: 0, clientX: 110, clientY: 100 }
  fireEvent.pointerDown(map, tap)
  fireEvent.pointerUp(map, tap)
  expect(post).toHaveBeenCalledTimes(2)
  click(confirm)
  const moved = placement(post, 3)
  expect(moved.latitude).toBeGreaterThan(first.latitude)
  expect(moved.longitude).toBeLessThan(first.longitude)
  await screen.findByRole('button', { name: own })
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
})

test('a failed placement keeps the drive available and editing clears the attempt', async () => {
  const post = setup()
  click(drive)
  await screen.findByRole('img', { name: /^Driving route/ })
  click('Place stop')
  centre()
  post.mockResolvedValueOnce(new Response('provider details', { status: 502 }))
  click(confirm)
  expect((await screen.findByRole('alert')).textContent).toMatch(/unchanged|not applied/i)
  expect(screen.queryByText(/provider details/)).toBeNull()
  screen.getByRole('img', { name: /^Driving route/ })
  expect(screen.queryByRole('button', { name: own })).toBeNull()
  click('Cancel')
  click('Back to edit')
  edit('Extra time in minutes', '4')
  click(drive)
  await screen.findByRole('img', { name: /^Driving route/ })
  expect(JSON.parse(String(post.mock.lastCall?.[1]?.body))).toEqual({ ...inputs, additional_time_seconds: 240 })
  expect(screen.queryByRole('alert')).toBeNull()
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
})

test('keeps the original via and requires a separate private-route decision after replanning', async () => {
  const post = setup()
  const via = { latitude: 57, longitude: 11.01 }
  post.mockResolvedValueOnce(journey(undefined, true, [via]))
    .mockImplementationOnce(async (_, init) => journey(JSON.parse(String(init?.body)).placed_stops[0].at, true, [via]))
  click('Add intermediate destination')
  edit('Intermediate 1 latitude', '57')
  edit('Intermediate 1 longitude', '11.01')
  click(drive)
  await screen.findByText('Use this route')
  click('Use this route')
  click('I confirm taking this route across private property')
  screen.getByText('Route confirmed')
  click('Place stop')
  centre()
  screen.getByLabelText('Private stretch 1')
  screen.getByText(/This route includes private property/)
  edit('Visit between', '0')
  edit('Visit between', '1')
  expect(post).toHaveBeenCalledTimes(1)
  click(confirm)
  await screen.findByRole('button', { name: own })
  const body = JSON.parse(String(post.mock.lastCall?.[1]?.body))
  const at: Point = body.placed_stops[0].at
  expect(body).toEqual({ ...inputs, intermediates: [via], placed_stops: [{ after: 1, at, access_confirmed_at: at }] })
  expect(screen.queryByText('Route confirmed')).toBeNull()
  screen.getByRole('button', { name: 'Use this route' })
})

test('moves the second stop before the first and returns to the original zones', async () => {
  const post = setup()
  post.mockResolvedValueOnce(recommendation([notice])).mockImplementation(async (_, init) => {
    const stops = JSON.parse(String(init?.body)).placed_stops as { at: Point }[]
    const locations = [origin, ...stops.map(s => s.at), destination]
    return Response.json({
      locations, zone_data_stale: false, placed_stop_indices: stops.map((_, i) => i + 1),
      legs: locations.slice(1).map((end, i) => ({ shape: [locations[i], end], warned: false })),
    })
  })
  fireEvent.click(screen.getByLabelText('Use my attribute order'))
  click('Plan journey')
  await screen.findByRole('button', { name: zone })
  click('Place stop')
  click(zone)
  click(confirm)
  await screen.findByRole('button', { name: own })
  click('Place stop')
  centre()
  click(confirm)
  await screen.findByRole('button', { name: 'Your stop 2' })
  click('Your stop 2')
  click('Move stop')
  fireEvent.keyDown(screen.getByRole('img', { name: /^Driving route/ }), { key: 'ArrowRight' })
  centre()
  edit('Visit between', '0')
  click(confirm)
  await screen.findByRole('button', { name: 'Your stop 2' })
  const stops = JSON.parse(String(post.mock.lastCall?.[1]?.body)).placed_stops
  expect(stops).toHaveLength(2)
  expect(stops[0].at.longitude).toBeGreaterThan(11.02)
  expect(stops[1]).toEqual({ after: 0, at: car, access_confirmed_at: car })
  click('Discard placed stops and return to zones')
  screen.getByRole('button', { name: zone })
  expect(post).toHaveBeenCalledTimes(4)
})

test('cancelling while a stop is being checked ignores even a late success', async () => {
  const post = setup()
  click(drive)
  await screen.findByRole('img', { name: /^Driving route/ })
  click('Place stop')
  centre()
  let complete!: (result: Response) => void
  post.mockImplementationOnce(() => new Promise(resolve => { complete = resolve }))
  click(confirm)
  const at = placement(post, 2)
  click('Cancel')
  expect(post.mock.lastCall?.[1]?.signal?.aborted).toBe(true)
  complete(journey(at))
  await post.mock.results.at(-1)!.value
  screen.getByRole('button', { name: 'Place stop' })
  expect(screen.queryByRole('button', { name: own })).toBeNull()
})
