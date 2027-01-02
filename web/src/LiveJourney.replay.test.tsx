import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import LiveJourney from './LiveJourney'
import { apiBaseUrl } from './api'
import verifiedReport from './testdata/private-visits.json?raw'
import privateRevisions from './testdata/private-review.json?raw'
import groupRevisions from './testdata/private-group.json?raw'
import groupFacts from './testdata/private-group-facts.json?raw'
import reserveRevisions from './testdata/private-reserve.json?raw'
import walkingReserveRevisions from './testdata/private-walk-reserve.json?raw'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const point = (longitude: number) => ({ latitude: 57, longitude })
const origin = point(11)
const first = point(11.02)
const second = point(11.04)
const locations = [origin, first, second, origin]
const token = 'A'.repeat(43)
const pier = { id: 82, name: 'Pier', stop: point(11.01) }
const oak = { id: 14, name: 'Oak', stop: point(11.03) }
const hill = { id: 35, name: 'Hill', stop: point(11.035) }

function proposal(revision = 0, compare = false) {
  const changed = revision === 1
  const zones = [pier, changed ? hill : oak]
  const map = {
    legs: [{ shape: [origin, pier.stop, first] }, { shape: [first, oak.stop, hill.stop, second] }, { shape: [second, origin] }],
    zones: zones.map(zone => ({ ...zone, ...zone.stop })),
  }
  const visits = zones.map(zone => ({ zone: zone.id, notices: [zone.name + ' parking unverified.'] }))
  const info = { map, stretch: false, zoneDataStale: false, additionalTimeSeconds: changed ? '160' : '120' }
  const routeInfo = [info]
  const routes = [visits]
  if (compare) {
    routes.unshift(visits.slice(0, 1))
    routeInfo.unshift({ ...info, additionalTimeSeconds: '60', map: { ...map, zones: map.zones.slice(0, 1) } })
  }
  return Response.json({
    routes, routeInfo,
    candidateLimitNotice: '',
    review: { token, revision, routes: routes.map(() => true), removed: changed ? oak.id : 0, suggested: changed ? hill.id : 0, canUndo: changed },
  })
}

const button = (name: string | RegExp) => screen.getByRole('button', { name })
const click = (name: string | RegExp) => fireEvent.click(button(name))
const plan = 'Plan journey'
const drive = 'Review driving route'
const edit = (name: string, value: number) => fireEvent.change(screen.getByLabelText(name), { target: { value: String(value) } })

function keepZones(count: number) {
  if (screen.queryByRole('button', { name: 'Review zones' })) click('Review zones')
  for (let i = 0; i < count; i++) {
    expect(screen.queryByText('Use this route')).toBeNull()
    click('Keep zone')
  }
}

function setup(direct: boolean | 'mixed' = false) {
  const post = vi.fn<(url: string, init: RequestInit) => Promise<Response>>()
  vi.stubGlobal('fetch', (url: string, init: RequestInit) =>
    url.startsWith('/tiles/') ? Promise.resolve(new Response(null, { status: 404 })) : post(url, init))
  render(<LiveJourney />)
  const points = direct === 'mixed' ? [origin, point(11.004), point(11.008)] :
    direct ? [origin, point(11.004)] : [origin, second, first, origin]
  for (const [i, location] of points.entries()) {
    const label = i === 0 ? 'Origin' : i === points.length - 1 ? 'Destination' : 'Intermediate ' + i
    if (i && i < points.length - 1) click('Add intermediate destination')
    edit(label + ' latitude', location.latitude)
    edit(label + ' longitude', location.longitude)
  }
  if (!direct) click('Move intermediate 2 up')
  edit('Extra time in minutes', 3)
  fireEvent.click(screen.getByLabelText('Use my attribute order'))
  return post
}

function request(post: ReturnType<typeof setup>, index: number, path: string) {
  const [url, init] = post.mock.calls[index]!
  expect(url).toBe(apiBaseUrl + path)
  expect(init.method).toBe('POST')
  return JSON.parse(String(init.body))
}

test.each(['confirm', 'undo', 'skip', 'walk'])('private reserve from the Go handler through %s', async decision => {
  const post = setup('mixed')
  const media = 'application/vnd.turfgps.private-review+json'
  const reserve = 'application/vnd.turfgps.reserve+json'
  const frames = JSON.parse(decision === 'walk' ? walkingReserveRevisions : reserveRevisions)
  const keep = decision === 'confirm' || decision === 'walk'
  for (const body of frames.slice(0, decision === 'skip' ? 2 : keep ? 3 : 4)) {
    post.mockResolvedValueOnce(Response.json(body, { headers: { 'Content-Type': media } }))
  }
  post.mockResolvedValueOnce(new Response(null, { status: 204, headers: { 'Content-Type': media } }))
  click(plan)
  await screen.findByRole('button', { name: /Suggest another.*PublicPark/ })
  expectPins('PublicPark')
  screen.getByText('Extra time · +1 min')
  click(/Suggest another.*PublicPark/)
  await screen.findByRole('group', { name: 'Optional reserve VisitPark' })
  expectPins()
  screen.getByText('Extra time · 0 min')
  screen.getByText(/Widens the route time range by up to \+1 min 30 s/)
  expect(request(post, 1, '/recommendations/review')).toEqual({ token, revision: 0, route: 0, action: 'reject', zone: 8 })
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  expect((button('Use this route') as HTMLButtonElement).disabled).toBe(true)
  expect(screen.queryByRole('button', { name: /I confirm/ })).toBeNull()
  expect(new Headers(post.mock.calls[1]![1].headers).get('Accept')).toContain(reserve)
  if (decision === 'skip') {
    click('Skip')
    await screen.findByText(/Reserve skipped/)
  } else {
    const accept = button('Accept reserve VisitPark')
    fireEvent.click(accept)
    fireEvent.click(accept)
    await screen.findByText('Reserve accepted.')
    expectPins('VisitPark')
    expect(screen.queryByRole('group', { name: 'Optional reserve VisitPark' })).toBeNull()
    screen.getByText('0 min to +1 min 30 s')
    expect(request(post, 2, '/recommendations/review')).toEqual({ token, revision: 1, route: 0, action: 'accept', zone: 7 })
    if (decision === 'undo') {
      click(/Undo/)
      await screen.findByText('Reserve removed.')
      expect(request(post, 3, '/recommendations/review')).toEqual({ token, revision: 2, route: 0, action: 'undo' })
      expectPins()
      screen.getByText('Extra time · 0 min')
      expect(screen.queryByText(/VisitPark|PublicPark|Uncertain coordinates|upper bound|Requires private road/)).toBeNull()
    }
  }
  if (keep) keepZones(1)
  click('Use this route')
  click(/I confirm taking/)
  click(/I confirm taking/)
  await screen.findByText('Route confirmed')
  expectPins(...(keep ? ['VisitPark'] : []))
  expect(screen.queryByRole('button', { name: /Undo|Suggest another|Accept reserve|I confirm/ })).toBeNull()
  screen.getByLabelText('Private stretch 1')
  const revision = decision === 'skip' ? 1 : keep ? 2 : 3
  expect(post).toHaveBeenCalledTimes(revision + 2)
  expect(request(post, revision + 1, '/recommendations/review')).toEqual({ token, revision, route: 0, action: 'verify' })
  expect(screen.queryAllByText('Requires private road')).toHaveLength(keep ? 1 : 0)
  if (keep) {
    screen.getByText('0 min to +1 min 30 s')
    expect(new Headers(post.mock.calls[3]![1].headers).get('Accept')).toContain(reserve)
  }
})

test('kept pins reveal individual facts at a shared stop without changing consent', async () => {
  const post = setup(true)
  const headers = { 'Content-Type': 'application/vnd.turfgps.private-review+json' }
  post.mockResolvedValueOnce(Response.json(JSON.parse(groupFacts)[0], { headers }))
  post.mockResolvedValueOnce(new Response(null, { status: 204, headers }))
  click(plan)
  await screen.findByText('Requires private road')
  keepZones(3)
  click(/^Zone 2, MiddlePark/)
  const row = screen.getByRole('listitem', { current: true })
  expect(row.textContent).toContain('Zone 2 of 3 · MiddlePark · Kept')
  expect(row.textContent).toContain('0 pts · 6 pts/h · +24 s')
  expect(row.textContent).toContain('12 m to this zone')
  screen.getByText('Extra time · +1 min 53 s')
  expect(screen.getAllByRole('button', { name: /Suggest another/ })).toHaveLength(3)
  expect(screen.queryByRole('button', { name: /Keep zone|Review zones|I confirm/ })).toBeNull()
  click('Use this route')
  click(/^Zone 1, NearPark/)
  expect(row.textContent).toContain('117 pts · 0 pts/h · Water Zone · +24 s')
  expect(row.textContent).toContain('6 m to this zone')
  expect(row.textContent).not.toContain('6 pts/h')
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  screen.getByText('This route includes private property. Please reconsider this route.')
  expect(post).toHaveBeenCalledTimes(1)
  const panel = screen.getByRole('region', { name: 'Stops and route details' })
  panel.scrollTop = 56
  click(/I confirm taking/)
  await screen.findByText('Route confirmed')
  expect(panel.scrollTop).toBe(0)
  screen.getByText('Extra time · +1 min 53 s')
  expect(row.textContent).not.toMatch(/Zone 1 of 3|pts|to this zone/)
  // Reselect the pre-confirmation pin, then switch within the same oversized visit.
  Object.defineProperty(panel, 'clientHeight', { value: 94 })
  Object.defineProperty(row, 'offsetHeight', { value: 110 })
  panel.getBoundingClientRect = () => new DOMRect(0, 277, 300, 94)
  row.getBoundingClientRect = () => new DOMRect(0, 277 + 40 - panel.scrollTop, 300, 110)
  const near = button(/^Zone 1, NearPark/)
  near.focus()
  panel.scrollTop = 56
  fireEvent.click(near, { detail: 0 })
  expect(document.activeElement).toBe(near)
  expect(panel.scrollTop).toBe(40)
  expect(row.textContent).toContain('Zone 1 of 3 · NearPark')
  expect(row.textContent).toContain('117 pts · 0 pts/h · Water Zone · +24 s')
  expect(row.textContent).toContain('6 m to this zone')
  for (let tap = 0; tap < 2; tap++) {
    panel.scrollTop = 56
    click(/^Zone 2, MiddlePark/)
    expect(panel.scrollTop).toBe(40)
    expect(row.textContent).toContain('Zone 2 of 3 · MiddlePark')
    expect(row.textContent).toContain('0 pts · 6 pts/h · +24 s')
    expect(row.textContent).toContain('12 m to this zone')
    expect(row.textContent).not.toMatch(/Zone 1 of 3|Water Zone|6 m to this zone/)
  }
  click(/^Zone 3, FarPark/)
  expect(row.textContent).toContain('0 pts · 0 pts/h · +36 s')
  expect(row.textContent).not.toMatch(/6 pts\/h|12 m to this zone/)
  // Rotation reflows the estimate and earlier stops without changing the active pin.
  row.getBoundingClientRect = () => new DOMRect(0, 277 + 84 - panel.scrollTop, 224, 160)
  fireEvent.resize(window)
  expect(panel.scrollTop).toBe(84)
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  expect(row.textContent).toContain('Requires private road')
  screen.getByText('Route confirmed')
  expect(screen.queryByText(/· Kept|· Pending/)).toBeNull()
  expect(screen.queryByRole('button', { name: /Suggest another|Use this route|Keep zone|Review zones|Undo|I confirm/ })).toBeNull()
  expect(post).toHaveBeenCalledTimes(2)
})

test('private group opt-in reprices FarPark after removing MiddlePark at the same stop', async () => {
  const post = setup(true)
  for (const body of JSON.parse(groupFacts)) {
    post.mockResolvedValueOnce(Response.json(body, { headers: { 'Content-Type': 'application/vnd.turfgps.private-review+json' } }))
  }
  click(plan)
  await screen.findByText('Requires private road')
  click('Review zones')
  expect(screen.getByText(/Zone 1 of 3 · NearPark/).textContent).toContain('117 pts · 0 pts/h · Water Zone · +24 s')
  click(/^Zone 3, FarPark/)
  expect(screen.getByText(/Zone 3 of 3 · FarPark/).textContent).toContain('0 pts · 0 pts/h · +36 s')
  click(/^Zone 2, MiddlePark/)
  expect(screen.getByText(/Zone 2 of 3 · MiddlePark/).textContent).toContain('0 pts · 6 pts/h · +24 s')
  click('Suggest another instead of MiddlePark at stop 1 (2 of 3)')
  await screen.findByText(/No replacement fits/)
  expect(request(post, 1, '/recommendations/review')).toEqual({ token, revision: 0, route: 0, action: 'reject', zone: 8 })
  for (const [, init] of post.mock.calls) {
    expect(new Headers(init.headers).get('Accept')?.split(/,\s*/)).toContain('application/vnd.turfgps.zone-facts+json')
  }
  click(/^Zone 2, FarPark/)
  expect(screen.getByText(/Zone 2 of 2 · FarPark/).textContent).toContain('0 pts · 0 pts/h · +48 s')
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
})

test('one shared car stop retains its notice through a middle rejection, Undo and final server verification', async () => {
  const post = setup(true)
  const media = 'application/vnd.turfgps.private-review+json'
  for (const body of JSON.parse(groupRevisions)) {
    post.mockResolvedValueOnce(Response.json(body, { headers: { 'Content-Type': media } }))
  }
  post.mockResolvedValueOnce(new Response(null, { status: 204, headers: { 'Content-Type': media } }))
  click(plan)
  await screen.findByText('Requires private road')
  click('Review zones')
  click('Keep zone')
  click(/Suggest another instead of MiddlePark/)
  await screen.findByText(/No replacement fits/)
  expect(request(post, 1, '/recommendations/review')).toEqual({ token, revision: 0, route: 0, action: 'reject', zone: 8 })
  expect(screen.queryByRole('button', { name: /Suggest another.*MiddlePark/ })).toBeNull()
  button(/NearPark at stop 1 \(1 of 2\)/)
  button(/FarPark at stop 1 \(2 of 2\)/)
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  keepZones(2)
  click(/Undo/)
  await screen.findByText('Zone restored.')
  button(/MiddlePark at stop 1 \(2 of 3\)/)
  keepZones(3)
  click('Use this route')
  click(/I confirm taking/)
  await screen.findByText('Route confirmed')
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  screen.getByText('NearPark, MiddlePark, FarPark')
  expect(screen.queryByRole('button', { name: /Suggest another|Undo/ })).toBeNull()
  expect(request(post, 3, '/recommendations/review')).toEqual({ token, revision: 2, route: 0, action: 'verify' })
})

test('replays the HTTP review through the last rejection and Undo without losing the route warning', async () => {
  const post = setup('mixed')
  const media = 'application/vnd.turfgps.private-review+json'
  for (const body of JSON.parse(privateRevisions)) {
    post.mockResolvedValueOnce(Response.json(body, { headers: { 'Content-Type': media } }))
  }
  post.mockResolvedValueOnce(new Response(null, { status: 204, headers: { 'Content-Type': media } }))
  click(plan)
  await screen.findByText('Requires private road')
  keepZones(2)
  click('Use this route')
  click(/Suggest another.*VisitPark/)
  await screen.findByText(/No replacement fits/)
  expect(screen.queryByText('Requires private road')).toBeNull()
  expect(screen.queryByRole('button', { name: /I confirm taking/ })).toBeNull()
  click(/Suggest another.*PublicPark/)
  await screen.findByRole('button', { name: /Undo/ })
  expect(screen.queryByRole('button', { name: /Suggest another/ })).toBeNull()
  screen.getByLabelText('Private stretch 1')
  click(/Undo/)
  await screen.findByText('Zone restored.')
  button(/Suggest another.*PublicPark/)
  expect(screen.queryByText('Requires private road')).toBeNull()
  keepZones(1)
  click('Use this route')
  click(/I confirm taking/)
  await screen.findByText('Route confirmed')
  screen.getByLabelText('Private stretch 1')
  expect(post).toHaveBeenCalledTimes(5)
  expect(request(post, 4, '/recommendations/review')).toEqual({ token, revision: 3, route: 0, action: 'verify' })
  for (const [i, [, init]] of post.mock.calls.entries()) {
    const accept = new Headers(init.headers).get('Accept')
    expect(accept).toContain(media)
    expect(accept?.includes('reserve+json')).toBe(i === 1 || i === 2)
  }
  for (const [revision, zone] of [7, 8, undefined].entries()) {
    expect(request(post, revision + 1, '/recommendations/review')).toEqual({
      token, revision, route: 0, action: zone ? 'reject' : 'undo', zone,
    })
  }
})

test('only an initial live plan negotiates a verified private visit and preserves its notice after confirmation', async () => {
  const post = setup().mockResolvedValueOnce(Response.json({
    routes: [[{ zone: pier.id, notices: ['Check signs.'] }]],
    candidateLimitNotice: '',
    routeInfo: [{
      stretch: false, zoneDataStale: false, additionalTimeSeconds: '120',
      map: {
        legs: [{ shape: [origin, pier.stop, first] }, { shape: [first, second] }, { shape: [second, origin] }],
        zones: [{ ...pier, ...pier.stop }],
        private_access: {
          warnings: [{ leg: 0, marked: [{ kind: 'way', osm_type: 'w', osm_id: '9100000000000000001', from: 0, to: 2 }] }],
          visits: [{ zone: pier.id, leg: 0, vertex: 1, mark: 0 }],
        },
      },
    }],
  }, { headers: { 'Content-Type': 'application/vnd.turfgps.private-visits+json' } }))
  click(plan)
  expect(new Headers(post.mock.calls[0]![1].headers).get('Accept')).toContain('application/vnd.turfgps.private-visits+json')
  await screen.findByText('Requires private road')
  screen.getByLabelText('Private stretch 1')
  keepZones(1)
  click('Use this route')
  click(/I confirm taking/)
  screen.getByText('Route confirmed')
  screen.getByText('Check signs.')
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  expect(post).toHaveBeenCalledTimes(1)
})

test('replays the verified planner response only under its matching media type', async () => {
  const post = setup(true)
  const type = 'application/vnd.turfgps.private-visits+json'
  const response = (body: string, media: string) => new Response(body, { headers: { 'Content-Type': media } })
  post.mockResolvedValueOnce(response(verifiedReport, 'application/json'))
    .mockResolvedValueOnce(response(await proposal().text(), type))
    .mockResolvedValueOnce(response(verifiedReport, type))
  for (let i = 0; i < 2; i++) {
    click(plan)
    await screen.findByText('The service returned an invalid report.')
    expect(screen.queryByText('Use this route')).toBeNull()
  }
  click(plan)
  const list = await screen.findByRole('list', { name: 'Route stops' })
  expect(list.textContent).toContain('VisitPark')
  screen.getByText('Requires private road')
  screen.getByText(/Zone data is stale/)
  keepZones(1)
  click('Use this route')
  click(/I confirm taking/)
  screen.getByText('Route confirmed')
  click('Back to edit')
  expect(screen.queryByText('Route confirmed')).toBeNull()
})

async function reviewSecondZone() {
  click(plan)
  await screen.findByRole('heading', { name: '2 zones' })
  click('Review zones')
  screen.getByRole('heading', { name: 'Pier' })
  click('Keep zone')
  screen.getByRole('heading', { name: 'Oak' })
  screen.getByText('Zone 2 of 2 · Stop 2 of 2')
}

function expectPins(...names: string[]) {
  const pins = screen.queryAllByRole('button', { name: /^Zone \d+,/ })
  expect(pins.map(pin => pin.getAttribute('aria-label'))).toEqual(names.map((name, i) => 'Zone ' + (i + 1) + ', ' + name))
}

test('round trip keeps the selected alternative through replacement, Keep, Undo and return to the planner', async () => {
  const post = setup().mockResolvedValueOnce(proposal(0, true))
    .mockResolvedValueOnce(proposal(1)).mockResolvedValueOnce(proposal(2))
  click(plan)
  await screen.findByRole('heading', { name: '1 zone' })
  keepZones(1)
  screen.getByText('1 of 1 kept · 0 to review')
  const dialog = screen.getByRole<HTMLDialogElement>('dialog', { hidden: true })
  dialog.showModal ??= () => { dialog.open = true }
  dialog.close ??= () => { dialog.open = false }
  click('Choose a route')
  click(/^Route 2/)
  expectPins('Pier', 'Oak')
  screen.getByText('+2 min')
  screen.getByText('0 of 2 kept · 2 to review')
  click('Review zones')
  click('Keep zone')
  screen.getByRole('heading', { name: 'Oak' })
  expect(request(post, 0, '/recommendations')).toMatchObject({
    origin, intermediates: [first, second], destination: origin, additional_time_seconds: 180,
  })
  click('Suggest another')
  click('Suggest another')
  await screen.findByRole('heading', { name: 'Hill' })
  expectPins('Pier', 'Hill')
  screen.getByText('0 of 2 kept · 2 to review')
  expect(request(post, 1, '/recommendations/review')).toEqual({ token, revision: 0, route: 1, action: 'reject', zone: oak.id })
  screen.getByText('Hill parking unverified.')
  screen.getByText(/Suggested replacement.*2 min 40 s/)
  click('Previous')
  screen.getByRole('heading', { name: 'Pier' })
  click('Keep zone')
  screen.getByRole('heading', { name: 'Hill' })
  click('Keep zone')
  screen.getByText('2 of 2 kept · 0 to review')
  screen.getByText('+2 min 40 s')
  screen.getByText('Replacement kept · Hill')
  expect(screen.queryByText(/Suggested zone|Suggested replacement|Oak parking/)).toBeNull()
  expect(post).toHaveBeenCalledTimes(2)
  click('Undo')
  click('Undo')
  await screen.findByRole('heading', { name: 'Oak' })
  screen.getByText('0 of 2 kept · 2 to review')
  expect(request(post, 2, '/recommendations/review')).toEqual({ token, revision: 1, route: 0, action: 'undo' })
  screen.getByText('Oak parking unverified.')
  expect(screen.queryByText('Hill parking unverified.')).toBeNull()
  click('Keep zone')
  screen.getByRole('heading', { name: '2 zones' })
  keepZones(1)
  expectPins('Pier', 'Oak')
  screen.getByText('2 of 2 kept · 0 to review')
  screen.getByText('+2 min')
  screen.getByText('Pier parking unverified.')
  screen.getByText('Oak parking unverified.')
  expect(screen.queryByText(/Hill|Undo|Route confirmed/)).toBeNull()
  expect(post).toHaveBeenCalledTimes(3)
  click('Back to edit')
  expect(document.activeElement).toBe(button(plan))
  expect(screen.getByLabelText<HTMLInputElement>('Intermediate 1 longitude').value).toBe(String(first.longitude))
})

function warnedDrive() {
  const marked = [{ kind: 'way', osm_type: 'w', osm_id: 7, from: 0, to: 1 }]
  return Response.json({
    locations, zone_data_stale: false,
    legs: [
      { shape: [origin, first], warned: false },
      { shape: [first, second], warned: false },
      { shape: [second, origin], warned: true, marked },
    ],
  })
}

test('late recommendation cannot replace a warned drive and explicit consent is confined to that review', async () => {
  let finish!: (response: Response) => void
  const post = setup().mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    .mockResolvedValueOnce(warnedDrive())
    .mockResolvedValueOnce(new Response(null, { status: 422 })).mockResolvedValueOnce(warnedDrive())
  click(plan)
  click(drive)
  expect(post.mock.calls[0]![1].signal?.aborted).toBe(true)
  expect(request(post, 1, '/journeys')).toEqual({
    origin, intermediates: [first, second], destination: origin, additional_time_seconds: 180,
  })
  const warning = await screen.findByRole('alert')
  expect(warning.textContent).toMatch(/private property/)
  expect(screen.queryByRole('button', { name: /Review zones|Keep zone/ })).toBeNull()
  const consent = 'I confirm taking this route across private property'
  expect(screen.queryByText(consent)).toBeNull()
  click('Use this route')
  click('Back to review')
  expect(screen.queryByText('Route confirmed')).toBeNull()
  click('Use this route')
  await act(async () => { finish(proposal()) })
  expect(screen.getByRole('alert')).toBe(warning)
  expect(screen.queryByText('Route confirmed')).toBeNull()
  click(consent)
  screen.getByText('Route confirmed')
  click('Back to edit')
  expect(document.activeElement).toBe(button(drive))
  click(plan)
  expect((await screen.findByRole('alert')).textContent).toContain('No stops can be shown.')
  expect(screen.queryByText(consent)).toBeNull()
  expect(screen.queryByText('Review zones')).toBeNull()
  expect(request(post, 2, '/recommendations')).toEqual(request(post, 0, '/recommendations'))
  edit('Extra time in minutes', 4)
  click(drive)
  await screen.findByRole('button', { name: 'Use this route' })
  expect(screen.queryByText('Route confirmed')).toBeNull()
  expect(screen.queryByText(consent)).toBeNull()
  expect(request(post, 3, '/journeys').additional_time_seconds).toBe(240)
})

test('leaving a pending replacement aborts it and a late reply cannot change a fresh review', async () => {
  let finish!: (response: Response) => void
  const post = setup().mockResolvedValueOnce(proposal())
    .mockReturnValueOnce(new Promise(resolve => { finish = resolve })).mockResolvedValueOnce(proposal())
  await reviewSecondZone()
  click('Suggest another')
  expect(button('Keep zone').hasAttribute('disabled')).toBe(true)
  click('Back to edit')
  expect(post.mock.calls[1]![1].signal?.aborted).toBe(true)
  await reviewSecondZone()
  await act(async () => { finish(proposal(1)) })
  screen.getByText('1 of 2 kept · 1 to review')
  screen.getByRole('heading', { name: 'Oak' })
  expect(screen.queryByText('Undo')).toBeNull()
  expect(screen.queryByRole('alert')).toBeNull()
})
