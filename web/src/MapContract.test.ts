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
const info = { stretch: false, zoneDataStale: false }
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
  expect(new Headers(init.headers).get('Accept')).toBe('application/vnd.turfgps.route+json, application/json')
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
