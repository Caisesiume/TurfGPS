import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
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
const midpoint = { latitude: expect.closeTo(57, 8), longitude: expect.closeTo(11.02, 8) }
const ranked = {
  ...inputs, max_walk_metres: 300, max_gain_metres: 12.5, max_gradient: 0.08,
  attribute_order: [9, 23, 22, 14, 3, 6, 16, 21, 15, 13, 8],
}

function refreshed(points: Point[], name: string) {
  const locations = [origin, ...points, destination]
  const alternatives = [[name, 'Quay'], ['Harbour']]
  const maps = alternatives.map((names, route) => {
    const zones = names.map((label, i) => {
      const stop = { latitude: 57, longitude: 11.03 + i * 0.005 + route * 0.001 }
      return { id: 200 + route * 10 + i, name: label, ...stop, stop }
    })
    return {
      locations, placed_stop_indices: points.map((_, i) => i + 1), zones,
      legs: locations.slice(1).map((end, i) => ({
        shape: i === points.length ? [locations[i], ...zones.map(z => z.stop), end] : [locations[i], end],
      })),
    }
  })
  return Response.json({
    candidateLimitNotice: '',
    routes: maps.map(map => map.zones.map(z => ({ zone: z.id, notices: [] }))),
    routeInfo: maps.map(map => ({ stretch: false, zoneDataStale: false, additionalTimeSeconds: '90', map })),
  })
}

function recommendation(notices: string[]) {
  // Neither the off-road zone nor the snapped route vertex is the chosen car point.
  const snapped = { ...car, longitude: 11.012346 }
  return Response.json({
    candidateLimitNotice: '',
    routes: [[{ zone: 102, notices }]],
    routeInfo: [{
      stretch: false, zoneDataStale: false, additionalTimeSeconds: '120',
      map: {
        legs: [{ shape: [origin, snapped, destination] }],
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

function setup(lookup: typeof fetch = async () => Response.json({ uncertain: false })) {
  const post = vi.fn<typeof fetch>(async (_, init) => journey(JSON.parse(String(init?.body)).placed_stops?.[0]?.at))
  vi.stubGlobal('fetch', (url: string, init: RequestInit) =>
    url === apiBaseUrl + '/stopping-notice' ? lookup(url, init) : post(url, init))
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

async function plan(uncertain = false) {
  return planRoute(recommendation(uncertain ? [notice] : []), zone)
}

async function planRoute(response: Response, pin: string) {
  const post = setup()
  post.mockResolvedValueOnce(response)
  fireEvent.click(screen.getByLabelText('Use my attribute order'))
  edit('Rank for Holy', '1')
  edit('Maximum walk (metres)', '300')
  edit('Maximum gain (metres)', '12,5')
  edit('Maximum gradient (ratio)', '0.08')
  click('Plan journey')
  await screen.findByRole('button', { name: pin })
  expect(JSON.parse(String(post.mock.lastCall?.[1]?.body))).toEqual(ranked)
  return post
}

function confirmRanked(post: ReturnType<typeof setup>, count: number, points: Point[]) {
  expect(post).toHaveBeenCalledTimes(count - 1)
  click(confirm)
  expect(post).toHaveBeenCalledTimes(count)
  expect(post).toHaveBeenLastCalledWith(apiBaseUrl + '/recommendations', expect.objectContaining({ method: 'POST' }))
  const body = JSON.parse(String(post.mock.lastCall?.[1]?.body))
  const actual: Point[] = body.placed_stops.map((stop: { at: Point }) => stop.at)
  expect(actual).toEqual(points)
  expect(body).toEqual({ ...ranked, placed_stops: actual.map(at => ({ after: 0, at, access_confirmed_at: at })) })
}

function replan(post: ReturnType<typeof setup>, name: string) {
  post.mockImplementationOnce(async (_, init) => {
    const stops: { at: Point }[] = JSON.parse(String(init?.body)).placed_stops
    return refreshed(stops.map(stop => stop.at), name)
  })
}

test('a replacement keeps its stop warning through explicit placement and starts a fresh search', async () => {
  const replacement = { ...car, longitude: 11.024 }
  const response = (changed: boolean) => {
    const stop = changed ? replacement : car
    const id = changed ? 208 : 102
    return Response.json({
      candidateLimitNotice: '',
      routes: [[{ zone: id, notices: [notice] }]],
      routeInfo: [{
        stretch: false, zoneDataStale: false, additionalTimeSeconds: changed ? '90' : '120',
        map: {
          legs: [{ shape: [origin, car, replacement, destination] }],
          zones: [{ id, name: changed ? 'Wharf' : 'Beacon', ...stop, stop }],
        },
      }],
      review: {
        token: 'A'.repeat(43), revision: changed ? 1 : 0, routes: [true],
        removed: changed ? 102 : 0, suggested: changed ? 208 : 0, canUndo: changed,
      },
    })
  }
  const post = await planRoute(response(false), zone)
  post.mockResolvedValueOnce(response(true))
  click('Review zones')
  click('Suggest another')
  const pin = 'Zone 1, Wharf'
  await screen.findByRole('button', { name: pin })
  click('Place stop')
  await act(async () => click(pin))
  expect(screen.getAllByText(notice)).toHaveLength(1)
  click('Cancel')
  click('Place stop')
  await act(async () => click(pin))
  replan(post, 'Pier')
  confirmRanked(post, 3, [replacement])
  await screen.findByRole('button', { name: 'Zone 1, Pier' })
  expect(screen.queryByRole('button', { name: 'Undo' })).toBeNull()
  expect(screen.getByText(notice)).toBeTruthy()
})

test('a cancelled reserve preview never becomes a placed stop after Undo expires', async () => {
  const beacon = { id: 102, name: 'Beacon', ...car, stop: car }
  const quay = { id: 201, name: 'Quay', latitude: 57, longitude: 11.03, stop: { ...car, longitude: 11.03 } }
  const oak = { id: 208, name: 'Oak', latitude: 57.0005, longitude: 11.025, stop: { ...car, longitude: 11.024 } }
  const bound = { coordinateBorderline: true, stoppingUnverified: true, upperBoundSeconds: '60' }
  const token = 'A'.repeat(43)
  function response(revision: number, zones: typeof beacon[]) {
    const map = { zones, legs: [{ shape: [origin, car, oak.stop, quay.stop, destination] }] }
    const time = zones.includes(oak)
      ? { additionalTimeRangeSeconds: { lower: '60', upper: '120' } }
      : { additionalTimeSeconds: String(zones.length * 60) }
    return Response.json({
      candidateLimitNotice: '',
      routes: [zones.map(z => z === oak ? { zone: z.id, notices: [notice], reserve: bound } : { zone: z.id, notices: [] })],
      routeInfo: [{ map, stretch: false, zoneDataStale: false, ...time }],
      review: {
        token, revision, routes: [true], canUndo: revision > 0, suggested: 0,
        removed: revision === 1 ? beacon.id : 0,
        reserve: revision === 1 ? { ...bound, zone: oak } : undefined,
      },
    })
  }

  const post = await planRoute(response(0, [beacon, quay]), zone)
  post.mockResolvedValueOnce(response(1, [quay])).mockResolvedValueOnce(response(2, [oak, quay]))
  click('Review zones')
  click('Suggest another')
  fireEvent.click(await screen.findByRole('button', { name: 'Accept reserve Oak' }))
  await screen.findByRole('heading', { name: 'Oak' })
  click('Place stop')
  await act(async () => click('Zone 1, Oak'))
  screen.getByText('57.000000, 11.024000')
  screen.getByRole('button', { name: confirm })
  click('Cancel')
  expect(post).toHaveBeenCalledTimes(3)

  post.mockResolvedValueOnce(new Response(null, { status: 410 }))
  click('Undo')
  expect((await screen.findByRole('alert')).textContent).toMatch(/expired.*original plan/)
  expect(JSON.parse(String(post.mock.lastCall?.[1]?.body))).toEqual({ token, revision: 2, route: 0, action: 'undo' })
  screen.getByRole('button', { name: zone })
  screen.getByRole('button', { name: 'Zone 2, Quay' })
  expect(screen.queryByRole('button', { name: /Oak/ })).toBeNull()

  click('Place stop')
  await act(async () => centre())
  replan(post, 'Pier')
  confirmRanked(post, 5, [midpoint])
  await screen.findByRole('button', { name: own })
})

test('placement keeps warnings with their zones while previewing a shared stop', async () => {
  const park = { ...car, longitude: 11.03 }
  const shared = 'Check signs at the quay.'
  const second = 'Check signs at the park.'
  await planRoute(Response.json({
    candidateLimitNotice: '',
    routes: [[
      { zone: 810, additionalZones: [102], notices: [shared, notice] },
      { zone: 526, notices: [second] },
    ]],
    routeInfo: [{
      stretch: false, zoneDataStale: false, additionalTimeSeconds: '120',
      map: {
        legs: [{ shape: [origin, car, park, destination] }],
        zones: [
          { id: 810, name: 'Pier', ...car, stop: car },
          { id: 102, name: 'Beacon', ...car, latitude: 57.0005, stop: car },
          { id: 526, name: 'Oak', ...park, stop: park },
        ],
      },
    }],
  }), 'Zone 2, Beacon')
  click('Place stop')

  function expectWarnings() {
    const quayLabel = screen.getByText('Stop 1 · Zones 1–2')
    const parkLabel = screen.getByText('Stop 2 · Zone 3')
    within(quayLabel.parentElement!).getByText(shared)
    within(parkLabel.parentElement!).getByText(second)
    for (const text of [shared, second, notice]) expect(screen.getAllByText(text)).toHaveLength(1)
  }

  expectWarnings()
  await act(async () => click('Zone 2, Beacon'))
  expectWarnings()
  screen.getByRole('button', { name: confirm })
})

test.each([true, false])('places the car point independently of zone review (uncertain = %s)', async uncertain => {
  const post = await plan(uncertain)
  click(zone)
  screen.getByRole('heading', { name: 'Beacon' })
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  expect(post).toHaveBeenCalledTimes(1)
  click('Place stop')
  expect(screen.queryAllByText(notice)).toHaveLength(uncertain ? 1 : 0)
  await act(async () => click(zone))
  expect(screen.queryAllByText(notice)).toHaveLength(uncertain ? 1 : 0)
  click('Cancel')
  click('Overview')
  click('Place stop')
  expect(screen.queryAllByText(notice)).toHaveLength(uncertain ? 1 : 0)
  await act(async () => click(zone))
  expect(screen.queryByText(notice) !== null).toBe(uncertain)
  expect(post).toHaveBeenCalledTimes(1)
  click('Cancel')
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  screen.getByRole('button', { name: 'Review zones' })
  click('Place stop')
  await act(async () => click(zone))
  expect(post).toHaveBeenCalledTimes(1)
  replan(post, 'Pier')
  confirmRanked(post, 2, [car])
  await screen.findByRole('button', { name: 'Zone 1, Pier' })
  screen.getByText(/1 placed stop ·/)
  expect(screen.queryByRole('button', { name: zone })).toBeNull()
  await screen.findByRole('button', { name: own })
  expect(screen.queryByText(notice) !== null).toBe(uncertain)
  click(own)
  expect(screen.queryByText(notice) !== null).toBe(uncertain)
  click('Move stop')
  await act(async () => centre())
  expect(post).toHaveBeenCalledTimes(2)
  replan(post, 'Dock')
  confirmRanked(post, 3, [midpoint])
  await screen.findByRole('button', { name: 'Zone 1, Dock' })
  expect(screen.queryByRole('button', { name: 'Zone 1, Pier' })).toBeNull()
  await screen.findByRole('button', { name: own })
  expect(screen.queryByText(notice)).toBeNull()
})

test('Enter picks the centre and a tap moves only the selected stop after fresh confirmation', async () => {
  const post = setup()
  click(drive)
  await screen.findByRole('img', { name: /^Driving route/ })
  click('Place stop')
  await act(async () => centre())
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
  await act(async () => { fireEvent.pointerUp(map, tap) })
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
  await act(async () => centre())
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
  await act(async () => centre())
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

test('reviews refreshed visits and alternatives, moves the second stop first and returns to edit', async () => {
  const post = await plan(true)
  expect(screen.queryByRole('button', { name: 'Choose a route' })).toBeNull()
  click('Place stop')
  await act(async () => click(zone))
  replan(post, 'Pier')
  confirmRanked(post, 2, [car])
  await screen.findByRole('button', { name: 'Zone 1, Pier' })
  click('Review zones')
  screen.getByRole('heading', { name: 'Pier' })
  click('Next zone')
  screen.getByRole('heading', { name: 'Quay' })
  click('Back to route')
  // jsdom exposes dialog.open but lacks the native modal methods.
  const dialog = screen.getByRole<HTMLDialogElement>('dialog', { hidden: true })
  dialog.showModal ??= () => { dialog.open = true }
  dialog.close ??= () => { dialog.open = false }
  click('Choose a route')
  click(/^Route 2/)
  screen.getByRole('button', { name: 'Zone 1, Harbour' })
  screen.getByRole('button', { name: own })
  screen.getByText(notice)
  expect(screen.queryByRole('button', { name: 'Zone 2, Quay' })).toBeNull()
  click('Choose a route')
  click(/^Route 1/)
  screen.getByRole('button', { name: 'Zone 1, Pier' })
  click('Place stop')
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Choose a route' }).disabled).toBe(true)
  await act(async () => centre())
  replan(post, 'Dock')
  confirmRanked(post, 3, [car, midpoint])
  await screen.findByRole('button', { name: 'Zone 1, Dock' })
  await screen.findByRole('button', { name: 'Your stop 2' })
  click('Your stop 2')
  click('Move stop')
  fireEvent.keyDown(screen.getByRole('img', { name: /^Driving route/ }), { key: 'ArrowRight' })
  await act(async () => centre())
  edit('Visit between', '0')
  replan(post, 'Bridge')
  confirmRanked(post, 4, [expect.any(Object), car])
  await screen.findByRole('button', { name: 'Zone 1, Bridge' })
  await screen.findByRole('button', { name: 'Your stop 2' })
  const stops = JSON.parse(String(post.mock.lastCall?.[1]?.body)).placed_stops
  expect(stops).toHaveLength(2)
  expect(stops[0].at.longitude).toBeGreaterThan(11.02)
  expect(stops[1]).toEqual({ after: 0, at: car, access_confirmed_at: car })
  screen.getByText(notice)
  expect(screen.queryByRole('button', { name: /Discard placed stops/ })).toBeNull()
  click('Back to edit')
  expect(screen.queryByRole('img', { name: /^Driving route/ })).toBeNull()
  expect(screen.queryByRole('button', { name: zone })).toBeNull()
  expect(screen.getByLabelText<HTMLInputElement>('Extra time in minutes').value).toBe('2,5')
  expect(post).toHaveBeenCalledTimes(4)
})

test.each(['422', 'stale placement echo'])('%s keeps the ranked plan and allows cancellation', async failure => {
  const post = await plan()
  click('Place stop')
  await act(async () => click(zone))
  post.mockResolvedValueOnce(failure === '422'
    ? new Response(null, { status: 422 })
    : refreshed([{ ...car, longitude: 11.01 }], 'Stale'))
  confirmRanked(post, 2, [car])
  await screen.findByRole('alert')
  click('Cancel')
  screen.getByRole('button', { name: zone })
  screen.getByRole('button', { name: 'Review zones' })
  expect(screen.queryByRole('button', { name: own })).toBeNull()
  expect(screen.queryByRole('button', { name: 'Zone 1, Stale' })).toBeNull()
  expect(post).toHaveBeenCalledTimes(2)
})

test('a stale response to a move retains the last checked stops and zones', async () => {
  const post = await plan(true)
  click('Place stop')
  await act(async () => click(zone))
  replan(post, 'Pier')
  confirmRanked(post, 2, [car])
  await screen.findByRole('button', { name: 'Zone 1, Pier' })
  click(own)
  click('Move stop')
  await act(async () => centre())
  post.mockResolvedValueOnce(refreshed([car], 'Stale'))
  confirmRanked(post, 3, [midpoint])
  await screen.findByRole('alert')
  click('Cancel')
  screen.getByRole('button', { name: 'Zone 1, Pier' })
  expect(screen.queryByRole('button', { name: 'Zone 1, Stale' })).toBeNull()
  click(own)
  screen.getByText(notice)
  expect(post).toHaveBeenCalledTimes(3)
})

test('a late ranked response after Cancel never replaces the plan', async () => {
  const post = await plan()
  click('Place stop')
  await act(async () => click(zone))
  let complete!: (result: Response) => void
  post.mockImplementationOnce(() => new Promise(resolve => { complete = resolve }))
  confirmRanked(post, 2, [car])
  click('Cancel')
  expect(post.mock.lastCall?.[1]?.signal?.aborted).toBe(true)
  await act(async () => { complete(refreshed([car], 'Late')) })
  screen.getByRole('button', { name: zone })
  expect(screen.queryByRole('button', { name: 'Zone 1, Late' })).toBeNull()
  expect(post).toHaveBeenCalledTimes(2)
})

test('cancelling while a stop is being checked ignores even a late success', async () => {
  const post = setup()
  click(drive)
  await screen.findByRole('img', { name: /^Driving route/ })
  click('Place stop')
  await act(async () => centre())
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

test('touch placement keeps private warnings and cancelling a move restores route review', async () => {
  const post = setup()
  post.mockImplementation(async (_, init) => journey(JSON.parse(String(init?.body)).placed_stops?.[0]?.at, true))
  click(drive)
  await screen.findByRole('button', { name: 'Use this route' })

  function checkCrossing() {
    screen.getByLabelText('Private stretch 1')
    screen.getByText('Private property')
    screen.getByText('This route includes private property. Please reconsider this route.')
    expect(screen.queryByRole('button', { name: 'Use this route' })).toBeNull()
  }

  async function tapPoint(clientX: number) {
    const map = screen.getByRole('img', { name: /^Driving route/ })
    const tap = { pointerType: 'touch', pointerId: 1, isPrimary: true, button: 0, clientX, clientY: 120 }
    fireEvent.pointerDown(map, tap)
    await act(async () => { fireEvent.pointerUp(map, tap) })
    checkCrossing()
    screen.getByRole('button', { name: confirm })
  }

  click('Place stop')
  checkCrossing()
  await tapPoint(140)
  expect(post).toHaveBeenCalledTimes(1)
  click(confirm)
  const first = placement(post, 2)
  const original = first.latitude.toFixed(6) + ', ' + first.longitude.toFixed(6)
  await screen.findByRole('button', { name: own })
  click(own)
  click('Move stop')
  checkCrossing()
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  await tapPoint(190)
  expect(screen.queryByText(original)).toBeNull()
  click('Cancel')
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  screen.getByRole('button', { name: 'Place stop' })
  click(own)
  screen.getByText(original)
  click('Cancel')
  click('Use this route')
  screen.getByRole('group', { name: 'Confirm route' })
  expect(post).toHaveBeenCalledTimes(2)
})

async function startPlacement(lookup: typeof fetch) {
  const post = setup(lookup)
  click(drive)
  await screen.findByRole('img', { name: /^Driving route/ })
  click('Place stop')
  return post
}

function panRight() {
  fireEvent.keyDown(screen.getByRole('img', { name: /^Driving route/ }), { key: 'ArrowRight' })
}

function previewNotice(uncertain: boolean) {
  const sheet = within(screen.getByRole('region', { name: 'Your stop' }))
  expect(sheet.queryAllByText(notice)).toHaveLength(uncertain ? 1 : 0)
  expect(sheet.getByRole<HTMLButtonElement>('button', { name: confirm }).disabled).toBe(false)
}

test('moving to the same restricted point shows one notice and cancel keeps the confirmed warning', async () => {
  const lookup = vi.fn<typeof fetch>(async () => Response.json({ uncertain: true }))
  const post = await startPlacement(lookup)
  await act(async () => centre())
  click(confirm)
  const at = placement(post, 2)
  await screen.findByRole('button', { name: own })
  click(own)
  click('Move stop')
  await act(async () => centre())
  expect(JSON.parse(String(lookup.mock.calls[1]![1]!.body))).toEqual(at)
  previewNotice(true)
  expect(screen.getAllByText(notice)).toHaveLength(1)
  click('Cancel')
  screen.getByText(notice)
  click(own)
  click('Move stop')
  panRight()
  await act(async () => centre())
  previewNotice(true)
  expect(screen.getAllByText(notice)).toHaveLength(2)
  click('Cancel')
  screen.getByText(notice)
  expect(post).toHaveBeenCalledTimes(2)
})

test('off-marker parking uncertainty follows placement and a move inside, then clears outside', async () => {
  const lookup = vi.fn<typeof fetch>()
    .mockResolvedValueOnce(Response.json({ uncertain: true }))
    .mockResolvedValueOnce(Response.json({ uncertain: true }))
    .mockResolvedValueOnce(Response.json({ uncertain: false }))
  const post = await startPlacement(lookup)
  expect(lookup).not.toHaveBeenCalled()
  const points: Point[] = []
  for (const [i, uncertain] of [true, true, false].entries()) {
    if (i) {
      click(own)
      click('Move stop')
    }
    for (let step = 0; step < i; step++) panRight()
    await act(async () => centre())
    previewNotice(uncertain)
    expect(lookup).toHaveBeenCalledTimes(i + 1)
    const init = lookup.mock.calls[i]![1]!
    expect(init).toMatchObject({
      method: 'POST', credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer',
    })
    expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
    expect(post).toHaveBeenCalledTimes(i + 1)
    click(confirm)
    const at = placement(post, i + 2)
    expect(JSON.parse(String(init.body))).toEqual(at)
    expect(points).not.toContainEqual(at)
    points.push(at)
    await screen.findByRole('button', { name: own })
    expect(screen.queryAllByText(notice)).toHaveLength(uncertain ? 1 : 0)
  }
})

test('a timed-out lookup warns and ignores a late unrestricted response', async () => {
  let complete!: (response: Response) => void
  const post = await startPlacement(() => new Promise(resolve => { complete = resolve }))
  vi.useFakeTimers()
  try {
    centre()
    expect(screen.getByRole<HTMLButtonElement>('button', { name: confirm }).disabled).toBe(true)
    await act(async () => { await vi.advanceTimersByTimeAsync(5000) })
    previewNotice(true)
    await act(async () => complete(Response.json({ uncertain: false })))
    previewNotice(true)
    expect(post).toHaveBeenCalledTimes(1)
  } finally {
    vi.useRealTimers()
  }
})

test('late lookups cannot erase a newer warning or revive a cancelled preview', async () => {
  const pending: ((response: Response) => void)[] = []
  const post = await startPlacement(() => new Promise(resolve => pending.push(resolve)))
  centre()
  click(confirm)
  expect(post).toHaveBeenCalledTimes(1)
  panRight()
  centre()
  expect(pending).toHaveLength(2)
  await act(async () => pending[1]!(Response.json({ uncertain: true })))
  previewNotice(true)
  await act(async () => pending[0]!(Response.json({ uncertain: false })))
  previewNotice(true)
  panRight()
  centre()
  expect(pending).toHaveLength(3)
  click('Cancel')
  await act(async () => pending[2]!(Response.json({ uncertain: true })))
  expect(screen.queryByText(notice)).toBeNull()
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  expect(post).toHaveBeenCalledTimes(1)
})

test.each(['offline', 'unverified', 'malformed'])('%s lookup keeps only generic uncertainty and allows confirmation', async failure => {
  const post = await startPlacement(async () => {
    if (failure === 'offline') throw new Error('provider details')
    if (failure === 'unverified') return Response.json({ uncertain: false }, { status: 503 })
    return Response.json({ reason: 'provider details' })
  })
  await act(async () => centre())
  previewNotice(true)
  expect(screen.queryByText(/provider details/)).toBeNull()
  expect(post).toHaveBeenCalledTimes(1)
  click(confirm)
  placement(post, 2)
  await screen.findByRole('button', { name: own })
  screen.getByText(notice)
})
