import { afterEach, expect, test, vi } from 'vitest'
import { fetchRecommendations } from './api'
import { parse } from './StopReview'
import { editReview, ReviewUnavailableError, verifyPrivateReview } from './zoneReview'

const media = 'application/vnd.turfgps.private-review+json'
const legacy = 'application/vnd.turfgps.private-visits+json'
const signal = new AbortController().signal
const reject = { action: 'reject', zone: 7, requestReserve: true } as const
const undo = { action: 'undo' } as const
const point = (n: number) => ({ latitude: 57, longitude: 11 + n / 1000 })
const input = { origin: point(0), intermediates: [point(4)], destination: point(8) }
const shape = (...indices: number[]) => ({ shape: indices.map(point) })
function payload(ids = [7], revision = 0, removed = 0, suggested = 0) {
  const legs = [shape(0, 1, 2, 3, 2, 4), shape(4, 5, 6, 7, 8)]
  const warnings = [{ leg: 0, marked: [{ kind: 'way', osm_type: 'w', osm_id: '9', from: 1, to: 5 }] }]
  const visits = ids.map(zone => zone === 7
    ? { zone, leg: 0, vertex: 2, mark: 0 }
    : { zone, leg: 1, vertex: zone - 7, mark: null })
  const zones = visits.map(({ zone: id, leg, vertex }) => {
    const stop = legs[leg]!.shape[vertex]!
    return { id, name: 'Park ' + id, ...stop, stop }
  })
  const map = { legs, zones, private_access: { warnings, visits } }
  return {
    routes: [ids.map(zone => ({ zone, notices: [] }))], candidateLimitNotice: '',
    routeInfo: [{ map, stretch: false, zoneDataStale: false, additionalTimeSeconds: String(ids.length * 60) }],
    review: { token: 'A'.repeat(43), revision, removed, suggested, canUndo: !!removed, routes: [true] },
  }
}
const initial = (body: unknown = payload()) => parse(JSON.stringify(body), 'service', input, 'review')
function respond(data: unknown, type = media) {
  const post = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(async () => Response.json(data, { headers: { 'Content-Type': type } }))
  vi.stubGlobal('fetch', post)
  return post
}
afterEach(() => { vi.unstubAllGlobals() })

test('only a current private revision may be confirmed, even when no edit was attempted', async () => {
  const post = respond({})
  const report = initial()
  const ok = () => new Response(null, { status: 204, headers: { 'Content-Type': media } })
  post.mockResolvedValueOnce(ok())
  await verifyPrivateReview(report, signal)
  checkHeaders(post)
  expect(JSON.parse(String(post.mock.calls[0]![1].body))).toEqual({
    token: 'A'.repeat(43), revision: 0, route: 0, action: 'verify',
  })
  for (const status of [200, 204, 409, 410, 422, 504]) {
    post.mockResolvedValueOnce(new Response(null, { status }))
    await expect(verifyPrivateReview(report, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  }
  post.mockRejectedValueOnce(new Error('offline'))
  await expect(verifyPrivateReview(report, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  post.mockImplementationOnce(async () => {
    report.review!.revision++
    return ok()
  })
  await expect(verifyPrivateReview(report, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  post.mockClear()
  await expect(verifyPrivateReview(report, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  expect(post).not.toHaveBeenCalled()
})

test('a lost private edit reply cannot authorize confirmation of the earlier revision', async () => {
  const post = respond({})
  post.mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValueOnce(new Response(null, { status: 504 }))
    .mockResolvedValueOnce(new Response(null, { status: 422 }))
  for (const report of [initial(), initial()]) {
    await expect(editReview(report, 0, reject, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  }
  await expect(editReview(initial(), 0, reject, signal)).rejects.not.toBeInstanceOf(ReviewUnavailableError)
})

function checkHeaders(post: ReturnType<typeof respond>, reserve = false) {
  const accept = new Headers(post.mock.calls[0]![1].headers).get('Accept')!
  for (const type of [media, legacy, 'application/vnd.turfgps.review+json', 'application/vnd.turfgps.route+json']) {
    expect(accept.split(', ')).toContain(type)
  }
  expect(accept.split(', ').includes('application/vnd.turfgps.reserve+json')).toBe(reserve)
}

test('negotiates distinct read-only and editable initial private reports', async () => {
  const post = respond(payload())
  const result = await fetchRecommendations(input, '3', signal, true)
  checkHeaders(post)
  expect(result.privateVisits).toBe('review')
  expect(parse(result.text!, 'service', input, result.privateVisits).review?.routes).toEqual([true])
  expect(() => parse(result.text!, 'service', input, true)).toThrow()
  expect((await fetchRecommendations(input, '3', signal)).error).toBeTruthy()
  const at = point(2)
  expect((await fetchRecommendations({ ...input, placements: [{ at, after: 0, accessConfirmedAt: at }] },
    '3', signal, true)).error).toBeTruthy()
  expect(new Headers(post.mock.calls.at(-1)![1].headers).get('Accept')).not.toContain('private')
  const readOnly = { ...payload(), review: undefined }
  respond(readOnly, legacy)
  expect((await fetchRecommendations(input, '3', signal, true)).privateVisits).toBe(true)
  expect(() => initial(readOnly)).toThrow()
})

test('empty, unproved or walkless grouped selections cannot start private review', () => {
  const grouped = payload([7, 8])
  grouped.routes = [[Object.assign(grouped.routes[0]![0]!, { additionalZones: [8] })]]
  const map = grouped.routeInfo[0]!.map
  map.zones[1]!.stop = point(2)
  map.private_access.visits = [Object.assign(map.private_access.visits[0]!, { additionalZones: [8] })]
  expect(() => initial(grouped)).toThrow()
  expect(() => initial(payload([]))).toThrow()
  const disabled = payload()
  disabled.review.routes = [false]
  expect(() => initial(disabled)).toThrow()
  const missing = payload()
  missing.routeInfo[0]!.map.private_access.warnings = []
  expect(() => initial(missing)).toThrow()
})

test('rejects unsolicited authority and changes to a validated report before sending', async () => {
  const post = respond(payload([], 1, 7))
  const report = initial()
  report.routeInfo![0]!.map!.private_access!.visits[0]!.vertex = 4
  await expect(editReview(report, 0, reject, signal)).rejects.toThrow()
  const readOnly = parse(JSON.stringify({ ...payload(), review: undefined }), 'service', input, true)
  readOnly.review = payload().review
  await expect(editReview(readOnly, 0, reject, signal)).rejects.toThrow()
  expect(post).not.toHaveBeenCalled()
})

test('last rejection keeps the warning and Undo restores the original occurrence', async () => {
  const report = initial()
  const missing = payload([], 1, 7)
  missing.routeInfo[0]!.map.private_access.warnings = []
  respond(missing)
  await expect(editReview(report, 0, reject, signal)).rejects.toThrow()
  const post = respond(payload([], 1, 7))
  const empty = await editReview(report, 0, reject, signal)
  checkHeaders(post, true)
  expect(empty).toMatchObject(payload([], 1, 7))
  const snapshot = { report, route: 0 }
  const drift = payload([7], 2)
  drift.routeInfo[0]!.map.private_access.visits[0]!.vertex = 4
  respond(drift)
  await expect(editReview(empty, 0, undo, signal, snapshot)).rejects.toThrow()
  const restored = respond(payload([7], 2))
  expect(await editReview(empty, 0, undo, signal, snapshot)).toMatchObject(payload([7], 2))
  checkHeaders(restored)
  report.routeInfo![0]!.map!.private_access!.visits[0]!.vertex = 4
  const forged = respond(drift)
  await expect(editReview(empty, 0, undo, signal, snapshot)).rejects.toThrow()
  expect(forged).not.toHaveBeenCalled()
})

test('a proved marked replacement for a clean stop can be undone', async () => {
  const report = initial(payload([8]))
  respond(payload([7], 1, 8, 7))
  const next = await editReview(report, 0, { ...reject, zone: 8 }, signal)
  expect(next).toMatchObject(payload([7], 1, 8, 7))
  const post = respond(payload([8], 2))
  await expect(editReview(next, 0, { action: 'accept', zone: 7 }, signal)).rejects.toThrow()
  await expect(editReview(next, 0, undo, signal, { report: initial(payload([8])), route: 0 })).rejects.toThrow()
  expect(post).not.toHaveBeenCalled()
  expect(await editReview(next, 0, undo, signal, { report, route: 0 })).toMatchObject(payload([8], 2))
})

test('mixed replacement retains exact warning and unaffected visit proofs', async () => {
  const report = initial(payload([7, 8]))
  const action = { ...reject, zone: 8 }
  const next = () => payload([7, 9], 1, 8, 9)
  respond(next())
  expect(await editReview(report, 0, action, signal)).toMatchObject(next())
  for (const type of [legacy, 'application/json']) {
    respond(next(), type)
    await expect(editReview(report, 0, action, signal)).rejects.toThrow()
  }
  const downgrade = next()
  respond({ ...downgrade, routeInfo: [{ ...downgrade.routeInfo[0],
    map: { ...downgrade.routeInfo[0]!.map, private_access: undefined } }] })
  await expect(editReview(report, 0, action, signal)).rejects.toThrow()
  const moved = next()
  moved.routeInfo[0]!.map.private_access.visits[0]!.vertex = 4
  const changed = next()
  changed.routeInfo[0]!.map.private_access.warnings[0]!.marked[0]!.osm_id = '10'
  const detour = next()
  detour.routeInfo[0]!.map.legs[1]!.shape[1] = point(10)
  const unproved = next()
  unproved.routeInfo[0]!.map.private_access.visits[1]!.vertex = 1
  for (const bad of [moved, changed, detour, unproved, payload([7, 9, 10], 1, 8, 9),
    { ...next(), review: { ...next().review, reserve: {} } }]) {
    respond(bad)
    await expect(editReview(report, 0, action, signal)).rejects.toThrow()
  }
})

function grouped(ids: number[], revision = 0, removed = 0, suggested = 0) {
  const body = payload([7, 8], revision, removed, suggested)
  const map = body.routeInfo[0]!.map
  const stop = point(2)
  const members = { zone: ids[0]!, ...(ids.length > 1 ? { additionalZones: ids.slice(1) } : {}) }
  Object.assign(body.routes[0]![0]!, members, { notices: ['Check parking'] })
  Object.assign(map.private_access.visits[0]!, members)
  const zones = ids.map(id => {
    const distance = id - 5
    const outbound = Array.from({ length: distance + 1 }, (_, i) => point(2 + i))
    return { id, name: 'Walk ' + id, stop, ...outbound.at(-1)!,
      walk: { outbound, return: [...outbound].reverse(), outbound_metres: distance, return_metres: distance } }
  })
  map.zones.splice(0, 1, ...zones)
  return { body, map, zones }
}

test('a pending reserve must own a separate visit and preserve every checked group prefix', async () => {
  const report = initial(grouped([7, 9, 11]).body)
  const { body, map, zones } = grouped([9, 11], 1, 7)
  function offer(vertex: number) {
    const stop = map.legs[1]!.shape[vertex]!
    const reserve = {
      coordinateBorderline: true, stoppingUnverified: true, upperBoundSeconds: '10',
      zone: { id: 12, name: 'Reserve', stop, ...stop },
      privateVisit: { zone: 12, leg: 1, vertex, mark: null }, requiresWalk: false,
    }
    respond({ ...body, review: { ...body.review, reserve } })
  }
  offer(1)
  await expect(editReview(report, 0, reject, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  offer(2)
  expect(await editReview(report, 0, reject, signal)).toMatchObject(body)
  zones[0]!.walk.outbound_metres++
  zones[0]!.walk.return_metres++
  offer(2)
  await expect(editReview(report, 0, reject, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
})

test.each([7, 9, 11])('rejects member %i and restores the exact checked group on Undo', async zone => {
  const ids = [7, 9, 11]
  const report = initial(grouped(ids).body)
  const remaining = grouped(ids.filter(id => id !== zone), 1, zone)
  const post = respond(remaining.body)
  const next = await editReview(report, 0, { ...reject, zone }, signal)
  checkHeaders(post, true)
  expect(JSON.parse(String(post.mock.calls[0]![1].body))).toMatchObject({ action: 'reject', zone })
  expect(next).toMatchObject(remaining.body)
  const snapshot = { report, route: 0 }
  const drift = grouped(ids, 2)
  drift.zones.find(z => z.id === zone)!.name += ' changed'
  respond(drift.body)
  await expect(editReview(next, 0, undo, signal, snapshot)).rejects.toBeInstanceOf(ReviewUnavailableError)
  const restored = grouped(ids, 2)
  respond(restored.body)
  expect(await editReview(next, 0, undo, signal, snapshot)).toMatchObject(restored.body)
})

test('editable groups require matching ordered proof and a priced prefix walk for every member', () => {
  const ids = [7, 9, 11]
  const wrong = grouped(ids)
  Object.assign(wrong.map.private_access.visits[0]!, { additionalZones: [11, 9] })
  const unpriced = grouped(ids)
  Object.assign(unpriced.zones[1]!.walk, { outbound_metres: undefined, return_metres: undefined })
  const fork = grouped(ids)
  fork.zones[2]!.walk.outbound[1]!.longitude++
  for (const bad of [wrong, unpriced, fork]) expect(() => initial(bad.body)).toThrow()
})

test('rejects forged retained walks, proof, notices and replacement groupings', async () => {
  const report = initial(grouped([7, 9, 11]).body)
  const next = () => grouped([7, 11], 1, 9)
  const moved = next()
  moved.map.private_access.visits[0]!.vertex = 4
  const notice = next()
  notice.body.routes[0]![0]!.notices = []
  const changed = next()
  Object.assign(changed.zones[1]!.walk, { outbound_metres: 20, return_metres: 20 })
  const unpriced = next()
  Object.assign(unpriced.zones[1]!.walk, { outbound_metres: undefined, return_metres: undefined })
  const missing = next()
  Object.assign(missing.map.private_access.visits[0]!, { additionalZones: undefined })
  for (const bad of [moved, notice, changed, missing, unpriced, grouped([7, 10, 11], 1, 9, 10),
    grouped([6, 7, 11], 1, 9, 6), grouped([7, 11, 12], 1, 9, 12)]) {
    respond(bad.body)
    await expect(editReview(report, 0, { ...reject, zone: 9 }, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  }
})

test('shortening to one member preserves its exact walk and Undo restores the previous revision', async () => {
  const report = initial(grouped([7, 9, 11]).body)
  respond(grouped([9, 11], 1, 7).body)
  const pair = await editReview(report, 0, reject, signal)
  const action = { ...reject, zone: 9 }
  const drift = grouped([11], 2, 9)
  drift.zones[0]!.walk.outbound[1]!.longitude++
  respond(drift.body)
  await expect(editReview(pair, 0, action, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  const single = grouped([11], 2, 9)
  respond(single.body)
  const next = await editReview(pair, 0, action, signal)
  expect(next.routes).toEqual(single.body.routes)
  const restored = grouped([9, 11], 3)
  respond(restored.body)
  const result = await editReview(next, 0, undo, signal, { report: pair, route: 0 })
  expect(result).toMatchObject(restored.body)
  const post = respond({})
  post.mockResolvedValueOnce(new Response(null, { status: 204, headers: { 'Content-Type': media } }))
  await verifyPrivateReview(result, signal)
  expect(JSON.parse(String(post.mock.calls[0]![1].body))).toMatchObject({ action: 'verify', revision: 3 })
})

test('a separate replacement can leave a private group intact but cannot split its visit', async () => {
  const report = initial(grouped([7, 9]).body)
  const action = { ...reject, zone: 8 }
  const replacement = grouped([7, 9], 1, 8, 10)
  const other = payload([10])
  replacement.body.routes[0]![1] = other.routes[0]![0]!
  replacement.map.zones[2] = other.routeInfo[0]!.map.zones[0]!
  replacement.map.private_access.visits[1] = other.routeInfo[0]!.map.private_access.visits[0]!
  respond(replacement.body)
  expect(await editReview(report, 0, action, signal)).toMatchObject(replacement.body)

  // Both singleton proofs are valid at different occurrences of the same point.
  const split = grouped([7, 9], 1, 8)
  split.map.zones.pop()
  split.body.routes = [[7, 9].map(zone => ({ zone, notices: [] }))]
  split.map.private_access.visits = [7, 9].map((zone, i) => ({ zone, leg: 0, vertex: 2 + i * 2, mark: 0 }))
  respond(split.body)
  await expect(editReview(report, 0, action, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
})
