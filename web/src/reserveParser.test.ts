import { expect, test } from 'vitest'
import { parse, parseReviewEdit } from './StopReview'

const point = { latitude: 57, longitude: 12 }
const zone = (id: number) => ({ id, name: String(id), ...point, stop: point })
const map = { legs: [{ shape: [point, { ...point, latitude: 58 }] }], zones: [1, 2, 3].map(zone) }
const reserve = { coordinateBorderline: true, stoppingUnverified: true, upperBoundSeconds: '0.000000001' }
const priced = { zone: 1, notices: [] }
const selected = { zone: 2, notices: ['Unverified'], reserve }
const visits = [priced, selected, { ...selected, zone: 3 }]
const range = { lower: '9223372036.854775805', upper: '9223372036.854775807' }
const info = { map, stretch: false, zoneDataStale: false, additionalTimeRangeSeconds: range }
const review = { token: 'A'.repeat(43), revision: 4, removed: 0, suggested: 0, canUndo: true, routes: [true] }
const accepted = { routes: [visits], routeInfo: [info], candidateLimitNotice: '', review }
const raw = JSON.stringify(accepted)
const accept = (data: unknown) => parseReviewEdit(JSON.stringify(data), map, 'accept')

test('selected reserves require an opted-in edit and the matching change metadata', () => {
  expect(accept(accepted)).toMatchObject(accepted)
  expect(() => parse(raw)).toThrow()
  expect(() => parse(raw, 'service')).toThrow()
  expect(() => parseReviewEdit(raw, map)).toThrow()
  expect(() => parseReviewEdit(raw, map, 'reserve')).toThrow()
  const pending = { ...reserve, zone: zone(5) }
  for (const change of [{ removed: 4 }, { removed: 4, reserve: pending }, { canUndo: false }]) {
    const data = { ...accepted, review: { ...review, ...change } }
    expect(parseReviewEdit(JSON.stringify(data), map, 'reserve')).toMatchObject(data)
    expect(() => accept(data)).toThrow()
  }
  for (const change of [{ suggested: 1 }, { reserve: pending }]) {
    expect(() => accept({ ...accepted, review: { ...review, ...change } })).toThrow()
  }
})

test('range is mutually exclusive with scalar time and sums only selected bounds exactly', () => {
  for (const invalid of [null, { ...range, extra: true }, { ...range, upper: '9223372036.854775806' },
    { lower: '9223372036.854775806', upper: '9223372036.854775808' },
    { lower: '0', upper: '0.0000000020' }, { lower: '0', upper: 2 }]) {
    expect(() => accept({ ...accepted, routeInfo: [{ ...info, additionalTimeRangeSeconds: invalid }] })).toThrow()
  }
  const scalar = { map, stretch: false, zoneDataStale: false, additionalTimeSeconds: '0' }
  const plain = { ...accepted, routes: [[priced, { ...priced, zone: 2 }, { ...priced, zone: 3 }]] }
  expect(() => accept(plain)).toThrow()
  expect(() => accept({ ...plain, routeInfo: [scalar] })).toThrow()
  expect(() => accept({ ...accepted, routeInfo: [scalar] })).toThrow()
  expect(() => accept({ ...accepted, routeInfo: [{ ...info, ...scalar }] })).toThrow()
})

test('selected reserves are standalone ordered visits with exact proof and distinct int32 IDs', () => {
  for (const change of [{ notices: [] }, { additionalZones: [] }, { reserve: null }, { reserve: { ...reserve, score: 1 } },
    { reserve: { ...reserve, stoppingUnverified: false } }, { reserve: { ...reserve, coordinateBorderline: false } },
    { reserve: { ...reserve, upperBoundSeconds: '0' } }, { zone: 3 }]) {
    expect(() => accept({ ...accepted, routes: [[priced, { ...selected, ...change }, visits[2]]] })).toThrow()
  }
  for (const text of [raw.replace('"zone":2', '"zone":2.0'), raw.replace('"reserve"', '"reser\\u0076e":null,"reserve"'),
    ...[1, 2147483648].map(id => raw.replace('"zone":2', '"zone":' + id).replace('"id":2', '"id":' + id))]) {
    expect(() => parseReviewEdit(text, map, 'accept')).toThrow()
  }
})

test('reject and undo restore scalar time after the last reserve leaves', () => {
  const scalar = { map: { ...map, zones: [zone(1)] }, stretch: false, zoneDataStale: false, additionalTimeSeconds: '0' }
  for (const change of [{ removed: 2 }, { canUndo: false }]) {
    const data = { ...accepted, routes: [[priced]], routeInfo: [scalar], review: { ...review, ...change } }
    expect(parseReviewEdit(JSON.stringify(data), map, 'reserve')).toMatchObject(data)
    expect(() => parseReviewEdit(JSON.stringify({ ...data, routeInfo: [{ ...scalar,
      additionalTimeRangeSeconds: range }] }), map, 'reserve')).toThrow()
  }
})

test('rejects selected IDs as removed, suggested or pending and checks the mapped walk', () => {
  for (const change of [{ removed: 2 }, { suggested: 2 }, { reserve: { ...reserve, zone: zone(3) } }]) {
    const data = { ...accepted, review: { ...review, removed: 4, ...change } }
    expect(() => parseReviewEdit(JSON.stringify(data), map, 'reserve')).toThrow()
  }
  const stop = { ...point, latitude: 56 }
  const walk = { outbound: [stop, point], return: [point, stop] }
  const walked = (fields: object) => ({ ...accepted, routeInfo: [{ ...info, map: {
    ...map, zones: [zone(1), { ...zone(2), stop, walk: { ...walk, ...fields } }, zone(3)],
  } }] })
  expect(accept(walked({}))).toMatchObject(walked({}))
  expect(() => accept(walked({ return: [point, point] }))).toThrow()
  expect(() => accept(walked({ outbound_metres: 5, return_metres: 5 }))).toThrow()
})

test('facts belong only to priced map zones, never accepted or proposed reserves', () => {
  const facts = { takeoverPoints: 0, pointsPerHour: 1 }
  const withFacts = (id: number) => ({ ...accepted, routeInfo: [{ ...info, map: { ...map,
    zones: map.zones.map(z => z.id === id ? { ...z, facts } : z) } }] })
  expect(accept(withFacts(1))).toMatchObject(withFacts(1))
  expect(() => accept(withFacts(2))).toThrow()
  const pending = { ...reserve, zone: { ...zone(5), facts } }
  const data = { ...accepted, review: { ...review, removed: 4, reserve: pending } }
  expect(() => parseReviewEdit(JSON.stringify(data), map, 'reserve')).toThrow()
})
