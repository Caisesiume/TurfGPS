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
const accept = 'application/vnd.turfgps.review+json, application/vnd.turfgps.route+json, application/json, application/vnd.turfgps.walk-distance+json, application/vnd.turfgps.zone-facts+json'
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

function checkRequest(post: ReturnType<typeof network>, index: number, body?: object, reserveUndo = false) {
  const [url, init] = post.mock.calls[index]!
  expect(url).toBe(apiBaseUrl + '/recommendations' + (body ? '/review' : ''))
  expect(init.method).toBe('POST')
  const headers = new Headers(init.headers)
  const optIn = body && 'action' in body && (body.action !== 'undo' || reserveUndo)
  expect(headers.get('accept')).toBe(accept + (optIn ? ', application/vnd.turfgps.reserve+json' : ''))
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

function keyboardFocus(button: HTMLElement) {
  // jsdom does not apply the browser's keyboard focus ring heuristic.
  const matches = button.matches.bind(button)
  const selector = vi.spyOn(button, 'matches').mockImplementation(query => query === ':focus-visible' || matches(query))
  try {
    button.focus()
  } finally {
    selector.mockRestore()
  }
}

test('initial keyboard review reveals cropped actions without scrolling the zone away', () => {
  network()
  render(view(report([pier, oak])))
  const route = screen.getByRole('region', { name: 'Route with zones' })
  const panel = screen.getByRole('region', { name: 'Route details' })
  route.getBoundingClientRect = () => new DOMRect(0, 0, 360, 740)
  click('Review zones')
  const suggest = screen.getByRole('button', { name: 'Suggest another' })
  // jsdom does not apply the responsive sticky rule.
  suggest.parentElement!.style.position = 'sticky'
  suggest.getBoundingClientRect = () => new DOMRect(136, 736 - route.scrollTop, 88, 96)
  panel.scrollTop = 90
  keyboardFocus(suggest)
  expectPinnedNavigation(suggest, 'Pier')
  expect(suggest.getBoundingClientRect().bottom).toBeLessThanOrEqual(736)
  // Landscape can clip the same sticky action inside a shorter scroll area.
  const wrapper = panel.parentElement!
  const offset = route.scrollTop
  route.getBoundingClientRect = () => new DOMRect(0, 0, 568, 320)
  wrapper.getBoundingClientRect = () => new DOMRect(24, 112, 544, 152)
  suggest.getBoundingClientRect = () => new DOMRect(160, 176 - wrapper.scrollTop, 199, 96)
  const matches = vi.spyOn(suggest, 'matches').mockReturnValue(true)
  fireEvent.resize(window)
  matches.mockRestore()
  expect(suggest.getBoundingClientRect().bottom).toBeLessThanOrEqual(260)
  expect(route.scrollTop).toBe(offset)
  expectPinnedNavigation(suggest, 'Pier')
})

test('enlarged in-flow actions bring the active zone along on focus, rotation and Previous', () => {
  network()
  render(view(report([pier, oak, hill, lake])))
  click('Zone 3, Hill')
  const panel = screen.getByRole('region', { name: 'Route details' })
  const suggest = screen.getByRole('button', { name: 'Suggest another' })
  const row = suggest.parentElement!
  // Model the narrow layout. A sticky row used to obscure the stopping
  // notice and resetting scrollTop on focus would hide an in-flow row.
  row.style.position = 'static'
  Object.defineProperty(row, 'offsetHeight', { value: 132 })
  Object.defineProperty(panel, 'clientHeight', { value: 192 })
  row.scrollIntoView = vi.fn()
  panel.scrollTop = 205
  keyboardFocus(suggest)
  expect(panel.scrollTop).toBe(205)
  expect(row.scrollIntoView).toHaveBeenCalledWith({ block: 'nearest' })
  expect(screen.getByRole('group', { name: 'Zone 3 · Hill' })).toBe(row)
  expect(row.contains(screen.getByRole('button', { name: 'Keep zone' }))).toBe(true)
  fireEvent.resize(window)
  expect(row.scrollIntoView).toHaveBeenCalledTimes(2)
  const previous = screen.getByRole('button', { name: 'Previous' })
  keyboardFocus(previous)
  const matches = vi.spyOn(previous, 'matches').mockReturnValue(true)
  fireEvent.click(previous)
  matches.mockRestore()
  expect(document.activeElement).toBe(previous)
  expect(screen.getByRole('group', { name: 'Zone 2 · Oak' })).toBe(row)
  expect(row.scrollIntoView).toHaveBeenCalledTimes(4)
})

test('Keep moves focus to each new zone so repeated Enter cannot keep it too', () => {
  network()
  render(view(report([pier, oak, hill, lake])))
  const button = (name: string) => screen.getByRole('button', { name })
  // jsdom does not dispatch the native button click for Enter.
  function enter() {
    const target = document.activeElement!
    if (fireEvent.keyDown(target, { key: 'Enter' }) && target instanceof HTMLButtonElement) fireEvent.click(target)
  }
  function keepTo(name: string) {
    button('Keep zone').focus()
    enter()
    const heading = screen.getByRole('heading', { name })
    expect(document.activeElement).toBe(heading)
    enter()
    expect(screen.getByRole('heading', { name })).toBe(heading)
  }

  click('Zone 2, Oak')
  keepTo('Hill')
  const panel = screen.getByRole('region', { name: 'Route details' })
  button('Keep zone').parentElement!.style.position = 'sticky'
  for (const name of ['Previous', 'Suggest another', 'Keep zone']) {
    panel.scrollTop = 106
    keyboardFocus(button(name))
    expectPinnedNavigation(button(name), 'Hill')
  }
  button('Previous').focus()
  enter()
  expect(document.activeElement).toBe(button('Previous'))
  expectPinnedNavigation(button('Previous'), 'Oak')
  enter()
  const pierHeading = screen.getByRole('heading', { name: 'Pier' })
  expect(document.activeElement).toBe(pierHeading)
  keepTo('Hill') // Skip the already kept Oak.
  keepTo('Lake')
  button('Keep zone').focus()
  enter()
  expect(document.activeElement).toBe(button('Review zones'))
  screen.getByText('4 of 4 kept · 0 to review')
})

// jsdom has no layout. Check that the retained control's row pins to the
// panel edge for keyboard focus while the new zone stays at the top.
function expectPinnedNavigation(button: HTMLElement, name: string) {
  const panel = screen.getByRole('region', { name: 'Route details' })
  expect(panel.scrollTop).toBe(0)
  expect(panel.contains(screen.getByRole('heading', { name }))).toBe(true)
  expect(document.activeElement).toBe(button)
  expect(button.parentElement?.classList.contains('has-[:focus-visible]:sticky')).toBe(true)
  expect(button.parentElement?.classList.contains('bottom-0')).toBe(true)
}

test('read-only review retains Next and Previous between endpoints and returns focus at both ends', () => {
  network()
  render(view({ ...report([pier, oak, hill, lake]), review: undefined }))
  click('Review zones')
  const panel = screen.getByRole('region', { name: 'Route details' })
  function traverse(direction: string, middle: string[], end: string) {
    const button = screen.getByRole('button', { name: direction })
    button.parentElement!.style.position = 'sticky'
    panel.scrollTop = 70
    keyboardFocus(button)
    expect(panel.scrollTop).toBe(0)
    for (const zone of middle) {
      panel.scrollTop = 90
      fireEvent.click(button)
      expectPinnedNavigation(button, zone)
    }
    fireEvent.click(button)
    expect(document.activeElement).toBe(screen.getByRole('heading', { name: end }))
  }
  traverse('Next zone', ['Oak', 'Hill'], 'Lake')
  traverse('Previous', ['Hill', 'Oak'], 'Pier')
})

test('only Keep records a zone at a shared stop and Review resumes the first outstanding choice', () => {
  const post = network()
  const data = report([pier, { ...oak, stop: pier.stop }, lake])
  render(view({ ...data, routes: [[{ zone: pier.id, additionalZones: [oak.id], notices: [] }, data.routes[0]![2]]] }))
  click('Zone 2, Oak')
  click('Overview')
  screen.getByText('0 of 3 kept · 3 to review')
  click('Zone 2, Oak')
  click('Keep zone')
  screen.getByRole('heading', { name: 'Lake' })
  click('Previous')
  screen.getByText('Kept')
  click('Overview')
  screen.getByText('1 of 3 kept · 2 to review')
  screen.getByText('Still to review · 1, 3')
  click('Review zones')
  screen.getByRole('heading', { name: 'Pier' })
  click('Keep zone')
  screen.getByRole('heading', { name: 'Lake' })
  click('Keep zone')
  screen.getByText('3 of 3 kept · 0 to review')
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Review zones' }))
  expect(post).not.toHaveBeenCalled()
})

test('switching editable routes clears choices even for the same zone', () => {
  network()
  const first = report([lake])
  const second = report([pier, lake])
  render(view({
    ...first, routes: [...first.routes, ...second.routes], routeInfo: [...first.routeInfo, ...second.routeInfo],
    review: { ...first.review, routes: [true, true] },
  }))
  click('Review zones')
  click('Keep zone')
  screen.getByText('1 of 1 kept · 0 to review')
  chooseSecondRoute()
  screen.getByText('0 of 2 kept · 2 to review')
})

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
  screen.getByText('0 of 2 kept · 2 to review')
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

test.each([201, 204, 409, 410, 'stale revision', 'moved zone'])('%s keeps the proposal browsable but requires replanning for edits', async failure => {
  const undo = report([pier, lake], failure === 'stale revision' ? 1 : 2)
  if (failure === 'moved zone') undo.routeInfo[0]!.map.zones[0]!.longitude += 0.001
  const status = typeof failure === 'number' ? failure : 200
  const response = status === 200 || status === 201
    ? Response.json(undo, { status })
    : new Response(status === 204 ? null : token, { status })
  const post = network()
    .mockResolvedValueOnce(Response.json(report([oak, lake], 1, pier.id, oak.id)))
    .mockResolvedValueOnce(response)
  render(view(report([pier, lake])))
  click('Review zones')
  click(/Suggest another/)
  await screen.findByRole('heading', { name: 'Oak' })
  click('Keep zone')
  click('Previous')
  click(failure === 410 ? /Suggest another/ : /Undo/)
  expect((await screen.findByRole('alert')).textContent).toMatch(/Replan your journey/)
  const retry = screen.queryByRole('button', { name: 'Undo' })
  if (retry) fireEvent.click(retry)
  expect(post).toHaveBeenCalledTimes(2)
  expect(screen.queryAllByRole('button', { name: /Suggest another|Undo|Keep zone/ })).toHaveLength(0)
  expect(screen.queryByText(/kept ·/)).toBeNull()
  pins('Oak', 'Lake')
  expect(screen.getByText('Oak parking notice.')).toBeTruthy()
  expect(document.body.textContent).not.toContain(token)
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

test.each([
  { failure: 422, message: /safe/i },
  { failure: 504, message: /timed out/i },
  { failure: 500, message: /Replan your journey/ },
  { failure: 'network', message: /Replan your journey/ },
])('$failure hides the previous undo success and allows another attempt', async ({ failure, message }) => {
  network()
    .mockResolvedValueOnce(Response.json(report([oak], 1, pier.id, oak.id)))
    .mockResolvedValueOnce(Response.json(report([pier], 2)))
    .mockImplementationOnce(async () => {
      if (typeof failure === 'string') throw new TypeError('Failed to fetch')
      return new Response(null, { status: failure })
    })
    .mockResolvedValueOnce(Response.json(report([hill], 3, pier.id, hill.id)))
  render(view(report([pier])))
  click('Review zones')
  click(/Suggest another/)
  await screen.findByRole('heading', { name: 'Oak' })
  click(/Undo/)
  await screen.findByText('Zone restored.')
  click(/Suggest another/)
  expect((await screen.findByRole('alert')).textContent).toMatch(message)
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
  click('Keep zone')
  click('Place stop')
  click('Zone 1, Oak')
  expect.soft(screen.queryAllByText(uncertainty)).toHaveLength(1)
  expect(screen.getByText('Oak parking notice.')).toBeTruthy()
  click('Cancel placement')
  screen.getByText('1 of 1 kept · 0 to review')
  pins('Oak')
  expect(screen.getByRole('button', { name: /Undo/ })).toBeTruthy()
  expect(post).toHaveBeenCalledTimes(1)
  click('Place stop')
  await act(async () => click('Zone 1, Oak'))
  click('Confirm access and add stop')
  await screen.findByRole('button', { name: 'Your stop 1' })
  screen.getByText('0 of 1 kept · 1 to review')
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

const bound = { coordinateBorderline: true, stoppingUnverified: true, upperBoundSeconds: '120.5' }
function offer() {
  const dropped = report([lake], 1, pier.id)
  return { ...dropped, review: { ...dropped.review, reserve: { ...bound, zone: { ...oak, ...oak.stop } } } }
}

function accepted() {
  const data = report([oak, lake], 2)
  return {
    ...data, review: { ...data.review, canUndo: true },
    routes: [[{ zone: oak.id, notices: [uncertainty], reserve: bound }, data.routes[0]![1]]],
    routeInfo: [{ ...data.routeInfo[0], additionalTimeSeconds: undefined,
      additionalTimeRangeSeconds: { lower: '60', upper: '180.5' } }],
  }
}

test.each([
  { width: 390, height: 844, offerHeight: 320, rowHeight: 84, reflow: 0 },
  { width: 844, height: 390, offerHeight: 200, rowHeight: 64, reflow: 120 },
])('Overview keeps the focused Lake notice visible with an optional reserve at $width × $height', async ({
  width, height, offerHeight, rowHeight, reflow,
}) => {
  network().mockResolvedValueOnce(Response.json(offer()))
  render(view(report([pier, lake])))
  click('Review zones')
  click(/Suggest another/)
  await screen.findByRole('group', { name: 'Optional reserve Oak' })
  const panel = screen.getByRole('region', { name: 'Route details' })
  const notice = () => screen.getByRole('button', { name: /Lake parking notice/ })

  // The panel occupies 39dvh. With an offer, Review zones scrolls with the content.
  const panelHeight = Math.round(height * 0.39)
  const top = height - panelHeight
  const offerTop = 112
  let rowTop = offerTop + offerHeight + 44
  let footerTop = rowTop + rowHeight + 8
  // Landscape simulates a saved scroll position from before a rotation.
  panel.scrollTop = footerTop + 60 - panelHeight - reflow
  fireEvent.click(notice())
  expect(screen.getByRole('heading', { name: 'Lake' })).toBeTruthy()

  const original = HTMLElement.prototype.getBoundingClientRect
  const bounds = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
    const contentTop = top - panel.scrollTop
    if (this === panel) return new DOMRect(0, top, width, panelHeight)
    if (this.hasAttribute('data-reserve-offer')) return new DOMRect(16, contentTop + offerTop, width - 32, offerHeight)
    if (this.hasAttribute('data-notice')) return new DOMRect(16, contentTop + rowTop, width - 32, rowHeight)
    if (this.textContent === 'Review zones') return new DOMRect(16, contentTop + footerTop, width - 32, 52)
    return original.call(this)
  })
  try {
    click('Overview')
    expect(screen.getByRole('group', { name: 'Optional reserve Oak' })).toBeTruthy()
    const row = notice()
    expect(document.activeElement).toBe(row)
    const rect = row.getBoundingClientRect()
    expect(rect.top).toBeGreaterThanOrEqual(top)
    expect(rect.bottom).toBeLessThanOrEqual(height)
    // Rotation after Overview reflows the offer above the still-focused row.
    const shift = height - rect.bottom + 8
    rowTop += shift
    footerTop += shift
    fireEvent.resize(window)
    expect(document.activeElement).toBe(row)
    expect(row.getBoundingClientRect().bottom).toBeLessThanOrEqual(height - 4)
    row.blur()
    const offset = panel.scrollTop
    rowTop += 32
    fireEvent.resize(window)
    expect(panel.scrollTop).toBe(offset)
  } finally {
    bounds.mockRestore()
  }
})

test('reserve actions scroll with their zone and never pin over Undo or warnings on keyboard focus', async () => {
  const post = network().mockResolvedValueOnce(Response.json(offer()))
    .mockResolvedValueOnce(Response.json(accepted()))
    .mockResolvedValueOnce(Response.json(report([lake], 3)))
  render(view(report([pier, lake])))
  click('Review zones')
  click('Suggest another')
  fireEvent.click(await screen.findByRole('button', { name: 'Accept reserve Oak' }))
  await screen.findByText('Reserve accepted.')
  screen.getByText(/Uncertain coordinates/)
  screen.getByText(uncertainty)
  screen.getByText(limit)
  const undo = screen.getByRole('button', { name: 'Undo' })
  const keep = screen.getByRole('button', { name: 'Keep zone' })
  // At 360 × 740 the height-based sticky row put Keep over Undo. jsdom has no hit testing.
  const pinning = [...keep.parentElement!.classList].filter(name => name.endsWith('sticky'))
  expect(pinning).toEqual([])
  const panel = screen.getByRole('region', { name: 'Route details' })
  expect(panel.scrollTop).toBe(0)
  const actions = screen.getByRole('group', { name: 'Zone 1 · Oak' })
  expect(panel.classList.contains('scroll-pb-16')).toBe(false)
  expect(actions.contains(keep)).toBe(true)
  actions.scrollIntoView = vi.fn()
  panel.scrollTop = 95
  for (const button of [screen.getByRole('button', { name: 'Suggest another' }), keep]) {
    keyboardFocus(button)
    expect(document.activeElement).toBe(button)
    expect(panel.scrollTop).toBe(95)
  }
  expect(actions.scrollIntoView).toHaveBeenCalledTimes(2)
  // When enlarged controls outgrow the panel, prioritize the focused button.
  Object.defineProperty(actions, 'offsetHeight', { value: 160 })
  Object.defineProperty(panel, 'clientHeight', { value: 120 })
  keep.scrollIntoView = vi.fn()
  fireEvent.resize(window)
  expect(keep.scrollIntoView).toHaveBeenCalledWith({ block: 'nearest' })
  keyboardFocus(undo)
  fireEvent.click(undo)
  await screen.findByText('Reserve removed.')
  pins('Lake')
  checkRequest(post, 2, { revision: 2, route: 0, action: 'undo' }, true)
  expect(post).toHaveBeenCalledTimes(3)
})

test('only explicit consent adds the reserve, widens time and allows undo to the dropped route', async () => {
  const post = network().mockResolvedValueOnce(Response.json(offer()))
    .mockResolvedValueOnce(Response.json(accepted()))
    .mockResolvedValueOnce(Response.json(report([lake], 3)))
  render(view(report([pier, lake])))
  click('Review zones')
  click(/Suggest another/)
  const add = await screen.findByRole('button', { name: 'Accept reserve Oak' })
  expect(document.activeElement).toBe(screen.getByRole('group', { name: 'Optional reserve Oak' }))
  expect(screen.getByText(/coordinates/i)).toBeTruthy()
  expect(screen.getByText(/upper bound/i)).toBeTruthy()
  screen.getByText('0 of 1 kept · 1 to review')
  pins('Lake')
  expect(post).toHaveBeenCalledTimes(1)
  fireEvent.click(add)
  await screen.findByRole('heading', { name: 'Oak' })
  pins('Oak', 'Lake')
  checkRequest(post, 1, { revision: 1, route: 0, action: 'accept', zone: oak.id })
  screen.getByText('0 of 2 kept · 2 to review')
  expect(screen.getByText('+1 min to +3 min 0.5 s')).toBeTruthy()
  expect(screen.getByText(uncertainty)).toBeTruthy()
  click('Overview')
  expect(screen.getByText(/Stop 1 · Zone 1 · Reserve · Oak/)).toBeTruthy()
  expect(screen.getByText('+1 min to +3 min 0.5 s')).toBeTruthy()
  expect(screen.queryByText(/Within time limit|Zone restored|Time unavailable/)).toBeNull()
  click('Undo')
  await screen.findByText('+1 min')
  pins('Lake')
  expect(screen.queryByRole('button', { name: /Accept reserve|Undo/ })).toBeNull()
})

test.each(['replacement', 'reserve'])('undoing reserve acceptance keeps earlier exclusions against a stale %s', async kind => {
  const stale = kind === 'replacement' ? report([pier], 4, lake.id, pier.id) : report([], 4, lake.id)
  const reply = kind === 'replacement' ? stale : {
    ...stale, review: { ...stale.review, reserve: { ...bound, zone: { ...pier, ...pier.stop } } },
  }
  network().mockResolvedValueOnce(Response.json(offer()))
    .mockResolvedValueOnce(Response.json(accepted()))
    .mockResolvedValueOnce(Response.json(report([lake], 3)))
    .mockResolvedValueOnce(Response.json(reply))
  render(view(report([pier, lake])))
  click('Review zones')
  click('Suggest another')
  fireEvent.click(await screen.findByRole('button', { name: 'Accept reserve Oak' }))
  await screen.findByRole('heading', { name: 'Oak' })
  click('Overview')
  click('Undo')
  await screen.findByText('+1 min')
  click('Review zones')
  await act(async () => click('Suggest another'))
  pins('Lake')
  expect(screen.getByRole('alert').textContent).toMatch(/Replan/)
  expect(screen.queryByRole('button', { name: /Accept reserve|Suggest another|Undo/ })).toBeNull()
  click('Overview')
  expect(screen.getByText('+1 min')).toBeTruthy()
  expect(screen.queryByText('Route confirmed')).toBeNull()
})

test.each([409, 410])('HTTP %i clears the pending reserve and blocks stale consent', async status => {
  network().mockResolvedValueOnce(Response.json(offer())).mockResolvedValueOnce(new Response(null, { status }))
  render(view(report([pier, lake])))
  click('Review zones')
  click(/Suggest another/)
  fireEvent.click(await screen.findByRole('button', { name: 'Accept reserve Oak' }))
  await screen.findByRole('alert')
  pins('Lake')
  expect(screen.queryByRole('button', { name: /Accept reserve|Undo/ })).toBeNull()
  expect(document.body.textContent).not.toContain('Oak')
})

test('skip keeps the dropped route and its undo without accepting or placing a stop', async () => {
  const post = network().mockResolvedValueOnce(Response.json(offer()))
    .mockResolvedValueOnce(Response.json(report([pier, lake], 2)))
  render(view(report([pier, lake])))
  click('Review zones')
  click(/Suggest another/)
  fireEvent.click(await screen.findByRole('button', { name: 'Skip' }))
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Review zones' }))
  pins('Lake')
  expect(screen.queryByRole('button', { name: /Accept reserve/ })).toBeNull()
  expect(post).toHaveBeenCalledTimes(1)
  click('Undo')
  await screen.findByRole('heading', { name: 'Pier' })
  pins('Pier', 'Lake')
})

test('stale data never enables consent', async () => {
  const data = report([pier, lake])
  const dropped = offer()
  data.routeInfo[0]!.zoneDataStale = dropped.routeInfo[0]!.zoneDataStale = true
  network().mockResolvedValueOnce(Response.json(dropped))
  render(view(data))
  click('Review zones')
  click(/Suggest another/)
  await screen.findByRole('button', { name: 'Undo' })
  pins('Lake')
  expect(screen.queryByRole('button', { name: /Accept reserve/ })).toBeNull()
})

test('a late acceptance cannot add a stop to another solve', async () => {
  let finish!: (response: Response) => void
  const post = network().mockResolvedValueOnce(Response.json(offer()))
    .mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
  const { rerender } = render(view(report([pier, lake])))
  click('Review zones')
  click(/Suggest another/)
  fireEvent.click(await screen.findByRole('button', { name: 'Accept reserve Oak' }))
  pins('Lake')
  const fresh = report([hill])
  fresh.review.token = 'B'.repeat(42) + 'A'
  rerender(view(fresh))
  expect(post.mock.calls[1]![1].signal?.aborted).toBe(true)
  await act(async () => { finish(Response.json(accepted())) })
  pins('Hill')
  expect(screen.queryByText(/upper bound/i)).toBeNull()
})

test('expiry clears accepted reserves and identifies the original solve', async () => {
  network().mockResolvedValueOnce(Response.json(offer())).mockResolvedValueOnce(Response.json(accepted()))
    .mockResolvedValueOnce(new Response(null, { status: 410 }))
  render(view(report([pier, lake])))
  click('Review zones')
  click(/Suggest another/)
  fireEvent.click(await screen.findByRole('button', { name: 'Accept reserve Oak' }))
  await screen.findByRole('heading', { name: 'Oak' })
  click('Undo')
  expect((await screen.findByRole('alert')).textContent).toMatch(/expired.*original plan/)
  pins('Pier', 'Lake')
  expect(screen.queryByText(/upper bound/i)).toBeNull()
  expect(screen.queryByRole('button', { name: /Accept reserve|Undo/ })).toBeNull()
})
