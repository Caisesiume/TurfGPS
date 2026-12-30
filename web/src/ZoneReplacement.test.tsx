import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import useStopEditor from './useStopEditor'
import RecommendedRoute from './RecommendedRoute'
import { parse } from './StopReview'
import { apiBaseUrl, fetchRecommendations } from './api'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const token = 'A'.repeat(43)
const accept = 'application/vnd.turfgps.review+json, application/vnd.turfgps.route+json, application/json, application/vnd.turfgps.walk-distance+json'
const uncertainty = 'We’re unsure whether you can stop here.'
const limit = 'Only some candidates were checked.'
const point = (longitude: number) => ({ latitude: 57, longitude })
const origin = point(11)
const at = point(11.04)
const destination = point(11.06)
const input = { origin, destination, placements: [{ after: 0, at, accessConfirmedAt: at }] }
const pier = { id: 21, name: 'Pier', stop: point(11.01) }
const oak = { id: 37, name: 'Oak', stop: point(11.02) }
const hill = { id: 45, name: 'Hill', stop: point(11.03) }
const lake = { id: 68, name: 'Lake', stop: point(11.05) }

function report(zones: typeof pier[], revision = 0, removed = 0, suggested = 0) {
  const map = {
    locations: [origin, at, destination], placed_stop_indices: [1],
    legs: [{ shape: [origin, pier.stop, oak.stop, hill.stop, at] }, { shape: [at, lake.stop, destination] }],
    zones: zones.map(zone => ({ ...zone, ...zone.stop })),
  }
  const seconds = zones.reduce((sum, zone) => sum + (zone === hill ? 120 : 60), 0)
  return {
    routes: [zones.map(({ id, name }) => ({ zone: id, notices: [uncertainty, name + ' parking notice.'] }))],
    candidateLimitNotice: limit,
    routeInfo: [{ map, stretch: seconds > 120, additionalTimeSeconds: String(seconds), zoneDataStale: false }],
    review: { token, revision, routes: [true], removed, suggested, canUndo: removed !== 0 },
  }
}

function network() {
  const post = vi.fn<(url: string, init: RequestInit) => Promise<Response>>()
  vi.stubGlobal('fetch', (url: string, init: RequestInit) =>
    url === apiBaseUrl + '/stopping-notice' ? Promise.resolve(Response.json({ uncertain: false })) :
    url.startsWith('/tiles/') ? Promise.resolve(new Response(null, { status: 404 })) : post(url, init))
  return post
}

function checkRequest(post: ReturnType<typeof network>, index: number, body?: object) {
  const [url, init] = post.mock.calls[index]!
  expect(url).toBe(apiBaseUrl + '/recommendations' + (body ? '/review' : ''))
  expect(init.method).toBe('POST')
  const headers = new Headers(init.headers)
  expect(headers.get('accept')).toBe(accept)
  expect(headers.get('content-type')).toBe('application/json')
  if (body) expect(JSON.parse(String(init.body))).toEqual({ token, ...body })
}

function view(data: object, revision = 0) {
  return <RecommendedRoute key={revision} report={parse(JSON.stringify(data), 'service', input)} onEdit={vi.fn()} />
}

function click(name: string | RegExp) {
  fireEvent.click(screen.getByRole('button', { name }))
}

function chooseSecondRoute() {
  const dialog = screen.getByRole<HTMLDialogElement>('dialog', { hidden: true })
  dialog.showModal ??= () => { dialog.open = true }
  dialog.close ??= () => { dialog.open = false }
  click('Choose a route')
  click(/^Route 2/)
}

function pins(...names: string[]) {
  expect(screen.queryAllByRole('button', { name: /^Zone \d+,/ }).map(pin => pin.getAttribute('aria-label')))
    .toEqual(names.map((name, i) => 'Zone ' + (i + 1) + ', ' + name))
  expect(screen.getAllByLabelText(/^Leg \d+$/)).toHaveLength(2)
}

test('replaces on the chosen route, rejects the suggestion, then keeps it and advances locally', async () => {
  const first = report([lake])
  const second = report([pier, lake])
  const initial = {
    ...first, routes: [...first.routes, ...second.routes], routeInfo: [...first.routeInfo, ...second.routeInfo],
    review: { ...first.review, routes: [false, true] },
  }
  const post = network()
    .mockResolvedValueOnce(Response.json(initial))
    .mockResolvedValueOnce(Response.json(report([oak, lake], 1, pier.id, oak.id)))
    .mockResolvedValueOnce(Response.json(report([hill, lake], 2, oak.id, hill.id)))
    .mockResolvedValueOnce(Response.json(report([oak, lake], 3)))
  const result = await fetchRecommendations(input, '2', new AbortController().signal)
  render(<RecommendedRoute report={parse(result.text!, 'service', input)} onEdit={vi.fn()} />)
  click('Review zones')
  expect(screen.queryByRole('button', { name: /Suggest another/ })).toBeNull()
  click('Overview')
  chooseSecondRoute()
  click('Review zones')
  click(/Suggest another/)
  await screen.findByRole('heading', { name: 'Oak' })
  pins('Oak', 'Lake')
  expect(screen.getByRole('button', { name: /Undo/ })).toBeTruthy()
  click(/Suggest another/)
  await screen.findByRole('heading', { name: 'Hill' })
  pins('Hill', 'Lake')
  expect(screen.getByText(uncertainty)).toBeTruthy()
  expect(screen.getByText('Hill parking notice.')).toBeTruthy()
  expect(screen.queryByText('Oak parking notice.')).toBeNull()
  expect(screen.getByText(limit)).toBeTruthy()
  expect(screen.getByText(/Stretch route exceeds/)).toBeTruthy()
  click(/Keep zone/)
  expect(screen.getByRole('heading', { name: 'Lake' })).toBeTruthy()
  expect(screen.getByText('Lake parking notice.')).toBeTruthy()
  click('Overview')
  expect(screen.getByText('+3 min')).toBeTruthy()
  expect(screen.getByText(/1 placed stop/)).toBeTruthy()
  pins('Hill', 'Lake')
  expect(post).toHaveBeenCalledTimes(3)
  checkRequest(post, 0)
  checkRequest(post, 1, { revision: 0, route: 1, action: 'reject', zone: pier.id })
  checkRequest(post, 2, { revision: 1, route: 0, action: 'reject', zone: oak.id })
  click(/Undo/)
  await screen.findByRole('heading', { name: 'Oak' })
  pins('Oak', 'Lake')
  expect(screen.queryByRole('button', { name: /Undo/ })).toBeNull()
  expect(screen.queryByText(/Stretch route exceeds/)).toBeNull()
  checkRequest(post, 3, { revision: 2, route: 0, action: 'undo' })
})

test('exhaustion leaves the drive and placed stop intact and allows one undo from zero zones', async () => {
  const post = network()
    .mockResolvedValueOnce(Response.json(report([], 1, pier.id)))
    .mockResolvedValueOnce(Response.json(report([pier], 2)))
  render(view(report([pier])))
  click('Review zones')
  click(/Suggest another/)
  await screen.findByText(/Zones with uncertain timing are unavailable\./)
  pins()
  expect(screen.getByText(/1 placed stop/)).toBeTruthy()
  expect(screen.getByText('0 min')).toBeTruthy()
  click(/Undo/)
  await screen.findByRole('button', { name: 'Zone 1, Pier' })
  pins('Pier')
  expect(screen.queryByRole('button', { name: /Undo/ })).toBeNull()
  expect(screen.queryByText(/Zones with uncertain timing/)).toBeNull()
  expect(screen.getByText(uncertainty)).toBeTruthy()
  checkRequest(post, 0, { revision: 0, route: 0, action: 'reject', zone: pier.id })
  checkRequest(post, 1, { revision: 1, route: 0, action: 'undo' })
})

test.each([409, 410])('HTTP %i keeps the proposal browsable but requires replanning for edits', async status => {
  const post = network()
    .mockResolvedValueOnce(Response.json(report([oak, lake], 1, pier.id, oak.id)))
    .mockResolvedValueOnce(new Response(token, { status }))
  render(view(report([pier, lake])))
  click('Review zones')
  click(/Suggest another/)
  await screen.findByRole('heading', { name: 'Oak' })
  click(status === 409 ? /Undo/ : /Suggest another/)
  expect((await screen.findByRole('alert')).textContent).toMatch(/Replan your journey/)
  pins('Oak', 'Lake')
  expect(screen.getByText('Oak parking notice.')).toBeTruthy()
  expect(document.body.textContent).not.toContain(token)
  expect(screen.queryByRole('button', { name: /Suggest another|Undo/ })).toBeNull()
  click('Next zone')
  expect(screen.getByRole('heading', { name: 'Lake' })).toBeTruthy()
  click('Back to route')
  click('Review zones')
  expect(screen.getByRole('alert').textContent).toMatch(/Replan your journey/)
  expect(screen.queryByRole('button', { name: /Suggest another|Undo/ })).toBeNull()
  expect(post).toHaveBeenCalledTimes(2)
})

test('switching routes preserves a conflict until a fresh solve', async () => {
  const first = report([pier])
  const second = report([lake])
  network().mockResolvedValueOnce(new Response(null, { status: 409 }))
  const { rerender } = render(view({
    ...first, routes: [...first.routes, ...second.routes], routeInfo: [...first.routeInfo, ...second.routeInfo],
    review: { ...first.review, routes: [true, true] },
  }))
  click('Review zones')
  click(/Suggest another/)
  await screen.findByRole('alert')
  click('Overview')
  chooseSecondRoute()
  click('Review zones')
  pins('Lake')
  expect(screen.getByRole('alert').textContent).toMatch(/Replan your journey/)
  expect(screen.queryByRole('button', { name: /Suggest another/ })).toBeNull()
  second.review.token = 'B'.repeat(42) + 'A'
  rerender(view(second))
  click('Review zones')
  expect(screen.queryByRole('alert')).toBeNull()
  expect(screen.getByRole('button', { name: /Suggest another/ })).toBeTruthy()
})

test('422 hides the previous undo success and allows another attempt', async () => {
  network()
    .mockResolvedValueOnce(Response.json(report([oak], 1, pier.id, oak.id)))
    .mockResolvedValueOnce(Response.json(report([pier], 2)))
    .mockResolvedValueOnce(new Response(null, { status: 422 }))
    .mockResolvedValueOnce(Response.json(report([hill], 3, pier.id, hill.id)))
  render(view(report([pier])))
  click('Review zones')
  click(/Suggest another/)
  await screen.findByRole('heading', { name: 'Oak' })
  click(/Undo/)
  await screen.findByText('Zone restored.')
  click(/Suggest another/)
  expect((await screen.findByRole('alert')).textContent).toMatch(/safe/i)
  expect(screen.queryByText('Zone restored.')).toBeNull()
  click(/Suggest another/)
  await screen.findByRole('heading', { name: 'Hill' })
  expect(screen.queryByRole('alert')).toBeNull()
})

test('an unsafe replacement leaves the selected zone and its notices in place', async () => {
  network().mockResolvedValueOnce(Response.json(report([hill], 1, pier.id, hill.id), { status: 422 }))
  render(view(report([pier])))
  click('Review zones')
  click(/Suggest another/)
  expect((await screen.findByRole('alert')).textContent).toMatch(/safe/i)
  pins('Pier')
  expect(screen.getByRole('heading', { name: 'Pier' })).toBeTruthy()
  expect(screen.getByText(uncertainty)).toBeTruthy()
  expect(screen.queryByRole('button', { name: /Undo/ })).toBeNull()
})

test('a late edit cannot replace a fresh solve', async () => {
  let finish!: (response: Response) => void
  const post = network().mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
  const { rerender } = render(view(report([pier])))
  click('Review zones')
  click(/Suggest another/)
  expect(post).toHaveBeenCalledTimes(1)
  const fresh = report([lake])
  fresh.review.token = 'B'.repeat(42) + 'A'
  // LiveJourney keys RecommendedRoute by the successful solve revision.
  rerender(view(fresh, 1))
  expect(post.mock.calls[0]![1].signal?.aborted).toBe(true)
  pins('Lake')
  await act(async () => { finish(Response.json(report([oak], 1, pier.id, oak.id))) })
  pins('Lake')
  expect(screen.queryByRole('button', { name: /Undo/ })).toBeNull()
})

test('legacy service maps still allow browsing without edits', () => {
  const post = network()
  render(view({ ...report([pier, lake]), review: undefined }))
  click('Review zones')
  expect(screen.queryByRole('button', { name: /Suggest another|Keep zone|Undo/ })).toBeNull()
  click('Next zone')
  expect(screen.getByRole('heading', { name: 'Lake' })).toBeTruthy()
  expect(post).not.toHaveBeenCalled()
})

test('cancelling placement keeps edits, confirming starts a new review and retains the stop warning', async () => {
  function unplaced(data: ReturnType<typeof report>) {
    return { ...data, routeInfo: data.routeInfo.map(info => ({
      ...info, map: { legs: info.map.legs, zones: info.map.zones },
    })) }
  }
  const initial = parse(JSON.stringify(unplaced(report([pier]))), 'service')
  function Review() {
    const journey = { origin, destination }
    const editor = useStopEditor({ input: journey, preferences: journey, minutes: '2' }, initial)
    return <RecommendedRoute key={editor.revision} report={editor.result?.report ?? initial} onEdit={vi.fn()} editor={editor} />
  }

  const fresh = report([pier])
  fresh.review.token = 'B'.repeat(42) + 'A'
  const map = fresh.routeInfo[0]!.map
  map.locations = [origin, oak.stop, destination]
  map.legs = [{ shape: [origin, pier.stop, oak.stop] }, { shape: [oak.stop, destination] }]
  const post = network()
    .mockResolvedValueOnce(Response.json(unplaced(report([oak], 1, pier.id, oak.id))))
    .mockResolvedValueOnce(Response.json(fresh))
    .mockResolvedValueOnce(new Response(null, { status: 410 }))
  render(<Review />)
  click('Review zones')
  click(/Suggest another/)
  await screen.findByRole('heading', { name: 'Oak' })
  click('Place stop')
  click('Zone 1, Oak')
  expect.soft(screen.queryAllByText(uncertainty)).toHaveLength(1)
  expect(screen.getByText('Oak parking notice.')).toBeTruthy()
  click('Cancel placement')
  pins('Oak')
  expect(screen.getByRole('button', { name: /Undo/ })).toBeTruthy()
  expect(post).toHaveBeenCalledTimes(1)
  click('Place stop')
  await act(async () => click('Zone 1, Oak'))
  click('Confirm access and add stop')
  await screen.findByRole('button', { name: 'Your stop 1' })
  pins('Pier')
  expect(screen.getByRole('status').textContent).toContain('Your stop 1 · ' + uncertainty)
  expect(screen.queryByRole('button', { name: /Undo/ })).toBeNull()
  expect(post).toHaveBeenCalledTimes(2)
  checkRequest(post, 1)
  const body = JSON.parse(String(post.mock.calls[1]![1].body))
  expect(body.placed_stops).toEqual([{ after: 0, at: oak.stop, access_confirmed_at: oak.stop }])
  expect(body).not.toHaveProperty('token')
  click('Review zones')
  click(/Suggest another/)
  await screen.findByRole('alert')
  checkRequest(post, 2, { token: fresh.review.token, revision: 0, route: 0, action: 'reject', zone: pier.id })
})
