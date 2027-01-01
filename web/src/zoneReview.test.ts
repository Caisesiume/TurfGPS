import { afterEach, expect, test, vi } from 'vitest'
import { apiBaseUrl } from './api'
import { parse } from './StopReview'
import { editReview } from './zoneReview'

const origin = { latitude: 57, longitude: 11 }
const destination = { latitude: 58, longitude: 12 }
const via = { latitude: 57.5, longitude: 11.5 }
const input = { origin, destination, placements: [{ after: 0, at: via, accessConfirmedAt: via }] }
const token = 'A'.repeat(43)
const signal = new AbortController().signal
const reject = { action: 'reject', zone: 2 } as const
const undo = { action: 'undo' } as const
const notice = 'We’re unsure whether you can stop here.'
function body(ids = [1, 2, 3], revision = 0, removed = 0, suggested = 0) {
  const map = {
    legs: [{ shape: [origin, via] }, { shape: [via, destination] }],
    locations: [origin, via, destination], placed_stop_indices: [1],
    zones: ids.map(id => ({ id, name: String(id), ...via, stop: via })),
  }
  return {
    routes: [ids.map(zone => ({ zone, notices: [notice] }))],
    candidateLimitNotice: 'Limited',
    routeInfo: [{ map, stretch: false, zoneDataStale: false, additionalTimeSeconds: String(ids.length) }],
    review: { token, revision, removed, suggested, canUndo: !!removed, routes: [true] },
  }
}
function initial() {
  const start = body()
  start.routes.unshift(body([1]).routes[0]!)
  start.routeInfo.unshift(body([1]).routeInfo[0]!)
  start.review.routes.unshift(false)
  return parse(JSON.stringify(start), 'service', input)
}
function reply(data: unknown, status = 200) {
  const request = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(async () => Response.json(data, { status }))
  vi.stubGlobal('fetch', request)
  return request
}
afterEach(() => { vi.unstubAllGlobals() })

const opted = { ...reject, requestReserve: true } as const
const zone = { id: 8, name: 'East', ...via, stop: origin }
const proposal = { zone, coordinateBorderline: true, stoppingUnverified: true, upperBoundSeconds: '120' }
function offered(reserve: unknown = proposal, data = body([1, 3], 1, 2)) {
  return { ...data, review: { ...data.review, reserve } }
}

test('only opt-in rejection negotiates a separate proposal, with unchanged request and checked route', async () => {
  const report = initial()
  const legacy = reply(body([1, 3], 1, 2))
  const plain = await editReview(report, 1, reject, signal)
  const request = reply(offered())
  await expect(editReview(report, 1, reject, signal)).rejects.toThrow(/plan/i)
  const next = await editReview(report, 1, opted, signal)
  const init = legacy.mock.calls[0]![1]
  expect(request.mock.calls[1]![1]).toEqual({
    ...init, headers: { ...init.headers, Accept: new Headers(init.headers).get('Accept') + ', application/vnd.turfgps.reserve+json' },
  })
  expect(next).toEqual({ ...plain, review: { ...plain.review, reserve: proposal } })
  expect(report).toEqual(initial())
  reply(body([1, 3], 1, 2))
  await expect(editReview(report, 1, opted, signal)).resolves.toEqual(plain)
  reply(body([3], 2, 1))
  expect((await editReview(next, 0, { ...opted, zone: 1 }, signal)).review).not.toHaveProperty('reserve')
  const snapshot = { report, route: 1 }
  reply(offered(proposal, body(undefined, 2)))
  await expect(editReview(next, 0, undo, signal, snapshot)).rejects.toThrow(/plan/i)
  const restored = reply(body(undefined, 2))
  expect((await editReview(next, 0, undo, signal, snapshot)).review).not.toHaveProperty('reserve')
  expect(restored.mock.calls[0]![1].headers).toEqual(init.headers)
})

test('checks reserve walks and retains exact positive nanoseconds', async () => {
  const walk = { outbound: [origin, via], return: [via, origin] }
  for (const upperBoundSeconds of ['0.000000001', '9223372036.854775807']) {
    const reserve = { ...proposal, zone: { ...zone, walk }, upperBoundSeconds }
    reply(offered(reserve))
    expect((await editReview(initial(), 1, opted, signal)).review?.reserve).toEqual(reserve)
  }
})

test('rejects unsolicited, contradictory or malformed reserve data', async () => {
  expect(() => parse(JSON.stringify(offered(proposal, body())), 'service', input)).toThrow()
  expect(() => parse(JSON.stringify({ ...body(), reserve: proposal }), 'service', input)).toThrow()
  const data = offered()
  const raw = JSON.stringify(data)
  for (const text of [raw.replace('"id":8', '"id":8.0000000000000001'),
    raw.replace('"reserve"', '"reser\\u0076e":null,"reserve"')]) {
    vi.stubGlobal('fetch', async () => new Response(text, { headers: { 'Content-Type': 'application/json' } }))
    await expect(editReview(initial(), 1, opted, signal)).rejects.toThrow(/plan/i)
  }
  for (const invalid of [
    offered(proposal, body([1, 3], 2, 2)), { ...data, review: { ...data.review, token: 'B'.repeat(43) } },
    offered(proposal, body([1, 4, 3], 1, 2, 4)), offered(proposal, body([1, 3], 1)),
    { ...data, accepted: true }, { ...data, review: { ...data.review, consent: true } },
    { ...data, routeInfo: [{ ...data.routeInfo[0], score: 1 }] },
    { ...data, routes: [[{ ...data.routes[0]![0], reserve: proposal }, data.routes[0]![1]]] },
    ...[null, [], {}, { ...proposal, score: 1 }, { ...proposal, accepted: true },
      { ...proposal, stoppingUnverified: false }, { ...proposal, coordinateBorderline: 1 },
      ...[0, '0', '-1', '+1', '01', '1e2', '1.0000000001', '9223372036.854775808', null]
        .map(upperBoundSeconds => ({ ...proposal, upperBoundSeconds })),
      ...[...[0, 1, 2, 3, 2147483648, '8', 8.5].map(id => ({ id })),
        { name: ' ' }, { longitude: 181 }, { stop: { ...via, accepted: true } }, { placement: 1 },
        { walk: { outbound: [origin, via], return: [via, destination] } },
        { walk: { outbound: [origin, via], return: [via, origin], outbound_metres: 20, return_metres: 20 } },
      ].map(change => ({ ...proposal, zone: { ...zone, ...change } })),
    ].map(value => offered(value)),
  ]) {
    reply(invalid)
    await expect(editReview(initial(), 1, opted, signal)).rejects.toThrow(/plan/i)
  }
})

test('rejects on selected route, then sends undo for route zero and verifies the snapshot', async () => {
  const report = initial()
  const request = reply(body([4, 1, 3], 1, 2, 4))
  const next = await editReview(report, 1, reject, signal)
  expect(next.review?.suggested).toBe(4)
  expect(request).toHaveBeenCalledWith(apiBaseUrl + '/recommendations/review', {
    method: 'POST', signal, credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/vnd.turfgps.review+json, application/vnd.turfgps.route+json, application/json, application/vnd.turfgps.walk-distance+json, application/vnd.turfgps.zone-facts+json',
    },
    body: JSON.stringify({ token, revision: 0, route: 1, action: 'reject', zone: 2 }),
  })
  const restored = reply(body(undefined, 2))
  expect((await editReview(next, 0, undo, signal, { report, route: 1 })).routes).toEqual([report.routes[1]])
  expect(JSON.parse(String(restored.mock.calls[0]![1].body))).toEqual({ token, revision: 1, route: 0, action: 'undo' })
})

test('reject and undo preserve checked walks regardless of point key order', async () => {
  function checked(revision: number, bend?: typeof via) {
    const data = revision === 1 ? body([1, 3], 1, 2) : body(undefined, revision)
    const first = data.routeInfo[0]!.map.zones[0]!
    first.stop = origin
    if (bend) Object.assign(first, { walk: { outbound: [origin, bend, via], return: [via, bend, origin] } })
    return data
  }
  const bend = { latitude: 57.1, longitude: 11.2 }
  const reordered = { longitude: bend.longitude, latitude: bend.latitude }
  const report = parse(JSON.stringify(checked(0, bend)), 'service', input)
  const snapshot = { report, route: 0 }
  reply(checked(1, reordered))
  const next = await editReview(report, 0, reject, signal)
  for (const change of [undefined, { ...bend, latitude: 57.2 }]) {
    reply(checked(1, change))
    await expect(editReview(report, 0, reject, signal)).rejects.toThrow(/plan/i)
    reply(checked(2, change))
    await expect(editReview(next, 0, undo, signal, snapshot)).rejects.toThrow(/plan/i)
  }
  reply(checked(2, reordered))
  expect((await editReview(next, 0, undo, signal, snapshot)).routeInfo).toEqual(report.routeInfo)
})

test('no suggestion still supports one exact undo', async () => {
  const report = initial()
  reply(body([1, 3], 1, 2))
  const next = await editReview(report, 1, reject, signal)
  const snapshot = { report, route: 1 }
  const changedEcho = initial()
  changedEcho.routeInfo![1]!.map!.locations![1] = origin
  const badSnapshot = reply(body(undefined, 2))
  await expect(editReview(next, 0, undo, signal, { report: changedEcho, route: 1 })).rejects.toThrow(/plan/i)
  expect(badSnapshot).not.toHaveBeenCalled()
  const changed = body(undefined, 2)
  changed.routeInfo[0]!.map.zones[1]!.name = 'Wrong'
  for (const invalid of [changed, body([1, 3, 2], 2), body([1, 4, 3], 2), body(undefined, 2, 1)]) {
    reply(invalid)
    await expect(editReview(next, 0, undo, signal, snapshot)).rejects.toThrow(/plan/i)
  }
  const request = reply(body(undefined, 2))
  await expect(editReview(next, 0, undo, signal)).rejects.toThrow()
  expect(request).not.toHaveBeenCalled()
  const restored = await editReview(next, 0, undo, signal, snapshot)
  expect(restored.review?.canUndo).toBe(false)
})

test('undo restores the selected unplaced stretch route without its comparison gain', async () => {
  function unplaced(ids: number[], revision = 0, removed = 0) {
    const data = body(ids, revision, removed)
    const { zones } = data.routeInfo[0]!.map
    const map = { zones, legs: [{ shape: [origin, destination] }] }
    return { ...data, routeInfo: [{ ...data.routeInfo[0]!, stretch: ids.length > 1, map }] }
  }
  const first = unplaced([1])
  const stretch = unplaced([1, 2])
  const report = parse(JSON.stringify({
    ...first, routes: [...first.routes, ...stretch.routes],
    routeInfo: [...first.routeInfo, { ...stretch.routeInfo[0], gain: [2] }],
    review: { ...first.review, routes: [true, true] },
  }), 'service')
  reply(unplaced([1], 1, 2))
  const next = await editReview(report, 1, reject, signal)
  expect(next.routeInfo?.[0]?.stretch).toBe(false)
  reply(unplaced([1, 2], 2))
  const restored = await editReview(next, 0, undo, signal, { report, route: 1 })
  expect(restored.routeInfo).toEqual(stretch.routeInfo)
})

test('invalid edits cannot alter checked drive, placement, notices, cap, status or other zones', async () => {
  const report = initial()
  const valid = body([1, 4, 3], 1, 2, 4)
  const { review, routes, routeInfo } = valid
  const info = routeInfo[0]!
  const { map } = info
  for (const invalid of [
    body([3, 4, 1], 1, 2, 4), body([1, 2, 3], 1, 2, 2), body([1, 3], 1, 2, 3),
    body([1, 4, 3], 1, 3, 4), body([1, 3], 1, 2, 4), body([1, 4, 3], 2, 2, 4),
    { ...valid, review: { ...review, token: 'B'.repeat(43) } }, { ...valid, review: undefined },
    { ...valid, review: { ...review, routes: [false] } },
    { ...valid, candidateLimitNotice: '' }, { ...valid, routes: [routes[0]!.map(s => ({ ...s, notices: [] }))] },
    ...[{ zoneDataStale: true }, { gain: [4] }, { additionalTimeSeconds: undefined },
      ...[{ placed_stop_indices: [2] }, { locations: [origin, origin, destination] },
        { legs: [...map.legs].reverse() }, { zones: [{ ...map.zones[0], stop: origin }, ...map.zones.slice(1)] },
      ].map(change => ({ map: { ...map, ...change } })),
    ].map(change => ({ ...valid, routeInfo: [{ ...info, ...change }] })),
  ]) {
    reply(invalid)
    await expect(editReview(report, 1, reject, signal)).rejects.toThrow(/plan/i)
  }
  expect(report).toEqual(initial())
})

test('invalid route, zone and undo never leave the browser', async () => {
  const request = reply({})
  const report = initial()
  await expect(editReview(report, 0, { ...reject, zone: 1 }, signal)).rejects.toThrow()
  await expect(editReview(report, 1, { ...reject, zone: 99 }, signal)).rejects.toThrow()
  await expect(editReview(report, 1, undo, signal)).rejects.toThrow()
  expect(request).not.toHaveBeenCalled()
})

test.each([400, 409, 410, 422, 504, 500, 201])('safe failure for HTTP %i', async status => {
  reply({ token }, status)
  await expect(editReview(initial(), 1, reject, signal)).rejects.toThrow(
    status === 422 ? /safe/i : status === 504 ? /timed out/i : /plan/i)
})

test('never surfaces tokens from transport errors, invalid JSON or duplicate keys', async () => {
  const raw = JSON.stringify(body([1, 3], 1, 2))
  for (const text of [token, raw.replace('"removed"', '"removed":0,"removed"'), raw.replace('[1]', '[1.0]')]) {
    vi.stubGlobal('fetch', async () => new Response(text, { headers: { 'Content-Type': 'application/json' } }))
    await expect(editReview(initial(), 1, reject, signal)).rejects.toThrow(/^Could not verify this change\. Replan your journey to review zones again\.$/)
  }
  vi.stubGlobal('fetch', async () => { throw new Error(token) })
  await expect(editReview(initial(), 1, reject, signal)).rejects.toThrow(/plan/i)
})

const accept = { action: 'accept', zone: zone.id } as const
const bend = { latitude: 57.1, longitude: 11.2 }
const walking = { ...zone, walk: { outbound: [origin, bend, via], return: [via, bend, origin] } }
const proof = { coordinateBorderline: true, stoppingUnverified: true, upperBoundSeconds: '120' }

function ranged(ids: number[], revision: number, removed = 0, canUndo = true) {
  const data = body(ids, revision, removed)
  const info = data.routeInfo[0]!
  const zones = info.map.zones.map(z => z.id === 8 ? walking : z)
  const count = ids.filter(id => id >= 8).length
  const lower = ids.length - count
  return {
    ...data, review: { ...data.review, canUndo },
    routes: [ids.map(zone => ({ zone, notices: [notice], reserve: zone >= 8 ? proof : undefined }))],
    routeInfo: [{ ...info, additionalTimeSeconds: undefined, map: { ...info.map, zones },
      additionalTimeRangeSeconds: { lower: String(lower), upper: String(lower + 120 * count) } }],
  }
}

async function pendingWalk() {
  reply(offered({ ...proposal, zone: walking }))
  return editReview(initial(), 1, opted, signal)
}

test('accept binds the exact pending ID, walk, warning, bound, subtotal and placements', async () => {
  const pending = await pendingWalk()
  const data = ranged([1, 8, 3], 2)
  const request = reply(data)
  await expect(editReview(initial(), 1, accept, signal)).rejects.toThrow()
  await expect(editReview(pending, 0, { ...accept, zone: 9 }, signal)).rejects.toThrow()
  expect(request).not.toHaveBeenCalled()
  const info = data.routeInfo[0]!
  const { map } = info
  for (const invalid of [
    ranged([1, 9, 3], 2), ranged([1, 3, 8, 9], 2), ranged([3, 8, 1], 2),
    { ...data, routes: [data.routes[0]!.map(stop => stop.reserve ? { ...stop, notices: [] } : stop)] },
    ...[{ stretch: true }, { additionalTimeRangeSeconds: { lower: '3', upper: '123' } },
      ...[{ locations: [origin, origin, destination] }, { placed_stop_indices: [0] },
        { legs: [...map.legs].reverse() }, { zones: [map.zones[0], zone, map.zones[2]] },
      ].map(change => ({ map: { ...map, ...change } })),
    ].map(change => ({ ...data, routeInfo: [{ ...info, ...change }] })),
  ]) {
    reply(invalid)
    await expect(editReview(pending, 0, accept, signal)).rejects.toThrow(/plan/i)
  }
  reply(data)
  pending.review!.reserve!.upperBoundSeconds = '119'
  await expect(editReview(pending, 0, accept, signal)).rejects.toThrow(/plan/i)
})

test('multiple accepted reserves retain their checked walks across edits and undo', async () => {
  const pending = await pendingWalk()
  reply(ranged([1, 8, 3], 2))
  const first = await editReview(pending, 0, accept, signal)
  const dropped = ranged([8, 3], 3, 1)
  const secondZone = body([9]).routeInfo[0]!.map.zones[0]!
  reply({ ...dropped, review: { ...dropped.review, reserve: { ...proof, zone: secondZone } } })
  const next = await editReview(first, 0, { ...opted, zone: 1 }, signal)
  reply(ranged([8, 3, 9], 4))
  const both = await editReview(next, 0, { ...accept, zone: 9 }, signal)
  const snapshot = { report: next, route: 0 }
  const changed = ranged([8, 3], 5, 0, false)
  changed.routeInfo[0]!.map.zones[0] = zone
  reply(changed)
  await expect(editReview(both, 0, undo, signal, snapshot)).rejects.toThrow()
  reply(ranged([8, 3], 5, 0, false))
  const restored = await editReview(both, 0, undo, signal, snapshot)
  expect(restored.routeInfo).toEqual(next.routeInfo)
  expect(restored.review?.reserve).toBeUndefined()
  reply(body([3], 6, 8))
  const priced = await editReview(restored, 0, { ...opted, zone: 8 }, signal)
  reply(ranged([8, 3], 7, 0, false))
  expect((await editReview(priced, 0, undo, signal, { report: restored, route: 0 })).routeInfo).toEqual(next.routeInfo)
})

test('accept preserves checked distances on retained zones', async () => {
  function measured<T extends { routeInfo: { map: { zones: object[] } }[] }>(data: T, metres: number) {
    Object.assign(data.routeInfo[0]!.map.zones[0]!, { stop: origin, walk: {
      outbound: [origin, via], return: [via, origin], outbound_metres: metres, return_metres: metres,
    } })
    return data
  }
  const start = parse(JSON.stringify(measured(body(), 50)), 'service', input)
  reply(offered({ ...proposal, zone: walking }, measured(body([1, 3], 1, 2), 50)))
  const pending = await editReview(start, 0, opted, signal)
  reply(measured(ranged([1, 8, 3], 2), 60))
  await expect(editReview(pending, 0, accept, signal)).rejects.toThrow()
  reply(measured(ranged([1, 8, 3], 2), 50))
  const accepted = await editReview(pending, 0, accept, signal)
  expect(accepted.routeInfo![0]!.map!.zones[0]!.walk?.outbound_metres).toBe(50)
})

test('reject and Undo preserve checked distances for every unchanged zone', async () => {
  function checked(ids: number[], revision: number, removed: number, metres: number) {
    const data = body(ids, revision, removed)
    Object.assign(data.routeInfo[0]!.map.zones[0]!, { stop: origin, walk: {
      outbound: [origin, via], return: [via, origin], outbound_metres: metres, return_metres: metres,
    } })
    return data
  }
  const start = parse(JSON.stringify(checked([1, 2], 0, 0, 50)), 'service', input)
  reply(checked([1], 1, 2, 60))
  await expect(editReview(start, 0, reject, signal)).rejects.toThrow()
  reply(checked([1], 1, 2, 50))
  const next = await editReview(start, 0, reject, signal)
  reply(checked([1, 2], 2, 0, 60))
  await expect(editReview(next, 0, undo, signal, { report: start, route: 0 })).rejects.toThrow()
  reply(checked([1, 2], 2, 0, 50))
  await expect(editReview(next, 0, undo, signal, { report: start, route: 0 })).resolves.toMatchObject({ routes: start.routes })
})

test('shared rejection can change marginal time only and Undo restores all facts', async () => {
  const facts = { takeoverPoints: 1, pointsPerHour: 0, typeId: 2, additionalTimeSeconds: '1' }
  function shared(revision: number, values: unknown) {
    const data = revision === 1 ? body([1], 1, 2) : body([1, 2], revision)
    if (revision !== 1) {
      data.routes[0]!.pop()
      Object.assign(data.routes[0]![0]!, { additionalZones: [2] })
    }
    Object.assign(data.routeInfo[0]!.map.zones[0]!, { facts: values })
    return data
  }
  const report = parse(JSON.stringify(shared(0, facts)), 'service', input)
  for (const changed of [undefined, { ...facts, typeId: undefined }, { ...facts, takeoverPoints: 2 }, { ...facts, pointsPerHour: 1 }]) {
    reply(shared(1, changed))
    await expect(editReview(report, 0, reject, signal)).rejects.toThrow()
  }
  const updated = { ...facts, additionalTimeSeconds: '1.000000001' }
  reply(shared(1, updated))
  const next = await editReview(report, 0, reject, signal)
  const snapshot = { report, route: 0 }
  reply(shared(2, updated))
  await expect(editReview(next, 0, undo, signal, snapshot)).rejects.toThrow()
  reply(shared(2, facts))
  expect(await editReview(next, 0, undo, signal, snapshot)).toMatchObject(shared(2, facts))
})

function pricedFirst<T extends { routeInfo: { map: { zones: object[] } }[] }>(data: T, additionalTimeSeconds = '1') {
  Object.assign(data.routeInfo[0]!.map.zones[0]!, { facts: { takeoverPoints: 1, pointsPerHour: 0, additionalTimeSeconds } })
  return data
}

test('reject preserves the exact marginal time of an unaffected singleton', async () => {
  const start = parse(JSON.stringify(pricedFirst(body())), 'service', input)
  reply(pricedFirst(body([1, 3], 1, 2), '999'))
  await expect(editReview(start, 0, reject, signal)).rejects.toThrow(/plan/i)
  reply(pricedFirst(body([1, 3], 1, 2)))
  await expect(editReview(start, 0, reject, signal)).resolves.toMatchObject({ review: { removed: 2 } })
})

test('accept preserves retained marginal time to the nanosecond', async () => {
  const start = parse(JSON.stringify(pricedFirst(body())), 'service', input)
  reply(pricedFirst(offered({ ...proposal, zone: walking })))
  const pending = await editReview(start, 0, opted, signal)
  reply(pricedFirst(ranged([1, 8, 3], 2), '1.000000001'))
  await expect(editReview(pending, 0, accept, signal)).rejects.toThrow(/plan/i)
  reply(pricedFirst(ranged([1, 8, 3], 2)))
  await expect(editReview(pending, 0, accept, signal)).resolves.toMatchObject({ review: { revision: 2 } })
})

test('a suggestion joining a visit can reprice only that visit', async () => {
  const start = pricedFirst(body([1, 2, 3, 5]))
  start.routes[0]!.pop()
  Object.assign(start.routes[0]![2]!, { additionalZones: [5] })
  const facts = { takeoverPoints: 1, pointsPerHour: 0, additionalTimeSeconds: '1' }
  Object.assign(start.routeInfo[0]!.map.zones[2]!, { facts })
  const report = parse(JSON.stringify(start), 'service', input)
  const next = pricedFirst(body([1, 4, 3, 5], 1, 2, 4), '0.5')
  next.routes[0] = [{ zone: 1, notices: [notice] }, { zone: 3, notices: [notice] }]
  Object.assign(next.routes[0][0]!, { additionalZones: [4] })
  Object.assign(next.routes[0][1]!, { additionalZones: [5] })
  const retained = next.routeInfo[0]!.map.zones[2]!
  Object.assign(retained, { facts: { ...facts, additionalTimeSeconds: '0.5' } })
  reply(next)
  await expect(editReview(report, 0, reject, signal)).rejects.toThrow(/plan/i)
  Object.assign(retained, { facts })
  reply(next)
  await expect(editReview(report, 0, reject, signal)).resolves.toMatchObject({ review: { suggested: 4 } })
})
