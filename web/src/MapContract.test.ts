import { afterEach, expect, test, vi } from 'vitest'
import { apiBaseUrl, fetchRecommendations } from './api'
import { parse } from './StopReview'

const origin = { latitude: 57, longitude: 11 }
const destination = { latitude: 58, longitude: 12 }
const legs = [{ shape: [origin, destination] }]
const zones = [7, 3, 5].map(id => ({
  id, name: 'Zone ' + id, ...origin, stop: id === 5 ? destination : origin,
}))
const route = [{ zone: 7, additionalZones: [3], notices: ['Check parking'] }, { zone: 5, notices: [] }]
const info = { stretch: false, zoneDataStale: false, additionalTimeSeconds: '12' }
function report(map?: unknown) {
  return JSON.stringify({ routes: [route], routeInfo: [{ ...info, map }], candidateLimitNotice: '' })
}

afterEach(() => { vi.unstubAllGlobals() })

test('requests route JSON and never retries a private crossing as notice-only', async () => {
  const request = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(async () => Response.json({ legs }, { status: 422 }))
  vi.stubGlobal('fetch', request)
  const signal = new AbortController().signal
  expect(await fetchRecommendations({ origin, destination }, '1', signal)).toEqual({ privateAccess: true })
  expect(request).toHaveBeenCalledTimes(1)
  const [url, init] = request.mock.calls[0]!
  expect(url).toBe(apiBaseUrl + '/recommendations')
  expect(new Headers(init.headers).get('Accept')).toBe('application/vnd.turfgps.review+json, application/vnd.turfgps.route+json, application/json, application/vnd.turfgps.walk-distance+json, application/vnd.turfgps.zone-facts+json')
})

test('keeps ordered shared walks, empty routes and notice-only fallbacks', () => {
  const map = { legs, zones }
  expect(parse(report(map), 'service').routeInfo?.[0]?.map).toEqual(map)
  expect(parse(report(), 'service').routeInfo?.[0]).toEqual(info)
  expect(parse(report(null)).source).toBe('file')
  const empty = { legs, zones: [] }
  expect(parse(JSON.stringify({ routes: [[]], routeInfo: [{ ...info, map: empty }], candidateLimitNotice: '' }),
    'service').routeInfo?.[0]?.map).toEqual(empty)
})

test('rejects malformed or mismatched live geometry', () => {
  for (const map of [
    null, {}, { legs: [], zones }, { legs, zones, corridors: [] },
    ...[null, { shape: [origin] }, { shape: [origin, null] },
      { shape: [origin, { ...destination, latitude: 91 }] },
      { ...legs[0], warned: true }, { ...legs[0], marked: [] },
    ].map(leg => ({ legs: [leg], zones })),
    ...[zones.slice(1), [...zones, zones[0]], [...zones].reverse(),
      ...[{ stop: destination }, { stop: null }, { name: ' ' }, { id: '3' },
        { latitude: -91 }, { longitude: 181 }, { stop: { ...origin, longitude: '11' } },
      ].map(change => [zones[0], { ...zones[1], ...change }, zones[2]]),
    ].map(items => ({ legs, zones: items })),
  ]) {
    expect(() => parse(report(map), 'service')).toThrow()
  }
})

test('binds each map to its own route and rejects partial responses', () => {
  const full = { ...info, map: { legs, zones } }
  const empty = { ...info, map: { legs, zones: [] } }
  const read = (routeInfo: unknown[]) => parse(JSON.stringify({
    routes: [route, []], routeInfo, candidateLimitNotice: '',
  }), 'service')
  expect(read([full, empty]).routeInfo).toEqual([full, empty])
  expect(() => read([empty, full])).toThrow()
  expect(() => read([full, info])).toThrow()
})

const via = { latitude: 57.5, longitude: 11.5 }
const placement = { after: 0, at: via, accessConfirmedAt: via }
const input = { origin, destination, intermediates: [via], placements: [placement, { ...placement, after: 1 }] }
const locations = [origin, via, via, via, destination]
const placedMap = {
  legs: locations.slice(1).map((end, i) => ({ shape: [locations[i], end] })),
  zones, locations, placed_stop_indices: [1, 3],
}

test.each(['missing leg', 'extra leg', 'missing time'])('rejects a second placed alternative with %s', fault => {
  const valid = { ...info, map: placedMap }
  const invalid = fault === 'missing time'
    ? { ...valid, additionalTimeSeconds: undefined }
    : { ...valid, map: { ...placedMap, legs: fault === 'missing leg' ? legs : [...placedMap.legs, ...legs] } }
  const body = JSON.stringify({ routes: [route, route], routeInfo: [valid, invalid], candidateLimitNotice: '' })
  expect(() => parse(body, 'service', input)).toThrow()
  expect(() => parse(report(placedMap), 'service', input)).not.toThrow()
})

test('requires exact merged locations and roles inside every placed recommendation map', () => {
  const read = (map: unknown) => parse(JSON.stringify({
    routes: [route, route], routeInfo: [{ ...info, map: placedMap }, { ...info, map }],
    candidateLimitNotice: 'Check: "parking".',
  }), 'service', input)
  expect(read(placedMap).routeInfo?.[1]?.map).toEqual(placedMap)
  for (const map of [
    undefined, { legs, zones }, { ...placedMap, placedStopIndices: [1, 3] },
    { ...placedMap, locations: [origin, via, via, origin, destination] },
    { ...placedMap, locations: locations.slice(1) },
    { ...placedMap, locations: [{ ...origin, lat: 57 }, ...locations.slice(1)] },
    ...[undefined, null, [1], [1, 1], [2, 3], [3, 1], ['1', 3]].map(placed_stop_indices =>
      ({ ...placedMap, placed_stop_indices })),
  ]) expect(() => read(map)).toThrow()
  expect(() => parse(report(placedMap), 'service')).toThrow()
  expect(parse(report(), 'service', { ...input, placements: [] }).routeInfo).toEqual([info])
})

test('rejects missing maps, duplicate fields and non-integer wire tokens for placed reports', () => {
  const body = report(placedMap)
  for (const text of [
    report(), JSON.stringify({ routes: [], routeInfo: [], candidateLimitNotice: '' }),
    body.replace('"locations"', '"locat\\u0069ons":[],"locations"'),
    body.replace('"placed_stop_indices"', '"placed_stop_indices":[],"placed_stop_indices"'),
    ...['1.0', '1e0', '1.00000000000000001'].map(n => body.replace('[1,3]', '[' + n + ',3]')),
  ]) expect(() => parse(text, 'service', input)).toThrow()
})

test('only initial mapped service reports admit unambiguous review metadata', () => {
  const review = { token: 'A'.repeat(43), revision: 0, routes: [true], removed: 0, suggested: 0, canUndo: false }
  const body = (value: unknown, map: unknown = { legs, zones }) =>
    JSON.stringify({ ...JSON.parse(report(map)), review: value })
  expect(parse(body(review), 'service').review).toEqual(review)
  expect(parse(body(review)).review).toBeUndefined()
  for (const change of [
    { token: 'A'.repeat(42) }, { token: 'A'.repeat(42) + '=' }, { revision: 1 }, { revision: undefined },
    { routes: [] }, { routes: [1] }, { routes: [true, false] }, { canUndo: true }, { removed: 7 },
    { suggested: 3 }, { extra: 1 },
  ]) expect(() => parse(body({ ...review, ...change }), 'service')).toThrow()
  for (const text of [
    body(null), body(review, null), body(review).replace('"review"', '"rev\\u0069ew":null,"review"'),
    body(review).replace('"revision"', '"revis\\u0069on":1,"revision"'),
    body(review).replace('"revision":0', '"revision":0.0'),
    body(review).replace('"zone":7', '"zone":7.0000000000000001'),
    body(review).replaceAll('"id":5', '"id":7').replace('"zone":5', '"zone":7'),
  ]) expect(() => parse(text, 'service')).toThrow()
})

test('accepts paired checked distances only on live walks and rejects inconsistent prefixes', () => {
  const first = { latitude: 57.1, longitude: 11 }
  const last = { latitude: 57.2, longitude: 11 }
  const measured = (outbound_metres: unknown, return_metres = outbound_metres) => ({ outbound_metres, return_metres })
  function payload(fields: object) {
    return report({ legs, zones: [
      { ...zones[0], ...first, facts: { takeoverPoints: 0, pointsPerHour: 1 }, walk: { outbound: [origin, first], return: [first, origin], ...measured(10) } },
      { ...zones[1], ...last, walk: { outbound: [origin, first, last], return: [last, first, origin], ...fields } },
      zones[2],
    ] })
  }
  const text = payload(measured(25.75))
  expect(parse(text, 'service').routeInfo![0]!.map!.zones[1]!.walk).toMatchObject(measured(25.75))
  expect(parse(text).routeInfo![0]!.map!.zones[1]!.walk).toBeUndefined()
  for (const fields of [{ outbound_metres: 20 }, { return_metres: 20 }, measured(20, 21),
    measured('20'), measured(null), measured(-1), measured(0), measured(9), { ...measured(20), total: 40 }]) {
    expect(() => parse(payload(fields), 'service')).toThrow()
  }
  expect(() => parse(text.replaceAll('25.75', '1e999'), 'service')).toThrow()
})

test('only service map zones expose exact optional facts', () => {
  const facts = { takeoverPoints: 0, pointsPerHour: 32767, typeId: 1, additionalTimeSeconds: '9223372036.854775807' }
  const payload = (facts: unknown) => report({ legs, zones: [{ ...zones[0], facts }, ...zones.slice(1)] })
  const raw = payload(facts)
  expect(parse(raw).routeInfo![0]!.map!.zones[0]).not.toHaveProperty('facts')
  expect(parse(raw, 'service').routeInfo![0]!.map!.zones[0]!.facts).toEqual(facts)
  for (const change of [{ typeId: undefined, additionalTimeSeconds: undefined },
    { typeId: 32767, pointsPerHour: 0, additionalTimeSeconds: '0' }]) {
    expect(() => parse(payload({ ...facts, ...change }), 'service')).not.toThrow()
  }
  for (const invalid of [null, [], {}, { ...facts, extra: true },
    ...['pointsPerHour', 'takeoverPoints', 'typeId'].flatMap(key =>
      [-1, 32768, 0.5, '1', null].map(value => ({ ...facts, [key]: value }))),
    { ...facts, typeId: 0 }, { ...facts, takeoverPoints: undefined }, { ...facts, pointsPerHour: undefined },
    ...[0, null, '-1', '-0', '00', '1.0', '9223372036.854775808'].map(additionalTimeSeconds => ({ ...facts, additionalTimeSeconds })),
  ]) expect(() => parse(payload(invalid), 'service')).toThrow()
  for (const text of [raw.replace('"typeId":1', '"typeId":1.0000000000000001'),
    raw.replace('"facts"', '"fac\\u0074s":null,"facts"'), raw.replace('"typeId"', '"typeId":2,"typeId"'),
    report().replace('"zone":7', '"zone":7,"facts":' + JSON.stringify(facts))]) {
    expect(() => parse(text, 'service')).toThrow()
  }
})
