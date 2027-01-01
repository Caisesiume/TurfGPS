import { expect, test } from 'vitest'
import { parse, parseReviewEdit } from './StopReview'

const a = { latitude: 57, longitude: 11 }
const b = { latitude: 58, longitude: 12 }
const legs = [{ shape: [a, b, a, b] }, { shape: [b, a, b] }]
const zones = [7, 9].map((id, i) => ({ id, name: 'Zone: ' + id, ...b, stop: i ? a : b }))
const route = zones.map(({ id }) => ({ zone: id, notices: [] }))
const way = { kind: 'way', osm_type: 'w', osm_id: '9223372036854775807', from: 0, to: 2 }
const barrier = { kind: 'barrier', osm_type: 'n', osm_id: '7', from: 2, to: 3, at: a }
const warnings = [{ leg: 0, marked: [way, barrier] }, { leg: 1, marked: [way] }]
const visits = route.map(({ zone }, leg) => ({ zone, leg, vertex: 1, mark: 0 }))
const access = { warnings, visits }
const map = { legs, zones, private_access: access }
const info = { stretch: false, zoneDataStale: false, additionalTimeSeconds: '12', map }
const report = { routes: [route], routeInfo: [info], candidateLimitNotice: '' }
const body = JSON.stringify(report)
const read = (text: string) => parse(text, 'service', undefined, true)
const withAccess = (private_access: unknown) => JSON.stringify({
  ...report, routeInfo: [{ ...info, map: { ...map, private_access } }],
})

test('only an opted-in initial service report carries exact private visits', () => {
  expect(read(body).routeInfo?.[0]?.map?.private_access).toEqual(access)
  expect(() => parse(body, 'service')).toThrow()
  expect(() => parse(body, 'file', undefined, true)).toThrow()
  expect(() => parseReviewEdit(body, { legs, zones })).toThrow()
  expect(() => parse(body, 'service', {
    origin: a, destination: b, placements: [{ after: 0, at: b, accessConfirmedAt: b }],
  }, true)).toThrow()
  expect(() => read(withAccess(undefined))).toThrow()
  expect(parse(withAccess(undefined), 'service').routeInfo?.[0]?.map).toEqual({ legs, zones })
})

test('rejects unsupported scope and misplaced or duplicate authority', () => {
  for (const text of [
    JSON.stringify({ ...report, routes: [route, route], routeInfo: [info, info] }),
    JSON.stringify({ ...report, review: null }),
    JSON.stringify({ ...report, routes: [[{ ...route[0], additionalZones: [] }, route[1]]] }),
    JSON.stringify({ ...report, routes: [[{ ...route[0], reserve: {} }, route[1]]] }),
    JSON.stringify({ ...report, routeInfo: [{ ...info, map: { legs, zones }, private_access: access }] }),
    body.replace('"mark":0', '"ma\\u0072k":1,"mark":0'),
    body.replaceAll('"zone":9', '"zone":7').replace('"id":9', '"id":7'),
  ]) expect(() => read(text)).toThrow()
})

test('requires complete ordered warnings and exact interior way occurrences', () => {
  for (const invalid of [
    null, {}, { ...access, permission: true },
    ...[[], warnings.slice(1), [...warnings].reverse(), [...warnings, warnings[1]],
      [...warnings, { leg: 2, marked: [way] }], [{ ...warnings[0], extra: true }, warnings[1]],
    ].map(warnings => ({ warnings, visits })),
    ...[[], visits.slice(1), [...visits].reverse(), [...visits, visits[1]],
      ...[{ mark: 1 }, { mark: 2 }, { vertex: 0 }, { vertex: 2 }, { vertex: 3 }, { leg: 1 },
        { zone: 9 }, { confirmed: true }].map(change => [{ ...visits[0], ...change }, visits[1]]),
    ].map(visits => ({ warnings, visits })),
    ...[[], [way, way], [barrier, way], [way, { ...barrier, at: undefined }],
      [way, { ...barrier, from: 1 }], [way, { ...way, osm_id: '2' }],
      ...[{ at: a }, { osm_type: 'n' }, { to: 4 }, { from: 1 }, { to: 1 },
        ...[7, '0', '01', '-1', '9223372036854775808'].map(osm_id => ({ osm_id })),
      ].map(change => [{ ...way, ...change }]),
    ].map(marked => ({ warnings: [{ leg: 0, marked }, warnings[1]], visits })),
  ]) expect(() => read(withAccess(invalid))).toThrow()
  expect(() => read(body.replace('"stop":' + JSON.stringify(b), '"stop":' + JSON.stringify(a)))).toThrow()
  expect(() => read(body.replace(JSON.stringify([a, b, a, b]), JSON.stringify([b, b, a, b])))).toThrow()
})

test('rejects noncanonical integer tokens before number rounding', () => {
  for (const key of ['leg', 'mark', 'vertex', 'zone', 'id', 'from', 'to']) {
    const pattern = new RegExp('"' + key + '":[0-9]+')
    expect(() => read(body.replace(pattern, '$&.00000000000000000001'))).toThrow()
  }
  expect(() => read(body.replace('"leg":0', '"leg":-0'))).toThrow()
})

test('repeated coordinates require distinct occurrences in driving order', () => {
  const shape = [a, b, a, b, a]
  const warnings = [{ leg: 0, marked: [{ ...way, to: 4 }] }]
  function repeated(first: number, second: number) {
    const visits = [first, second].map((vertex, i) => ({ zone: route[i]!.zone, leg: 0, vertex, mark: 0 }))
    const map = { legs: [{ shape }], zones: zones.map(zone => ({ ...zone, stop: b })), private_access: { warnings, visits } }
    return JSON.stringify({ ...report, routeInfo: [{ ...info, map }] })
  }
  expect(() => read(repeated(1, 3))).not.toThrow()
  expect(() => read(repeated(3, 1))).toThrow()
  expect(() => read(repeated(1, 1))).toThrow()
})

test('mixed visits require explicit unaffected evidence on an intact unmarked leg', () => {
  const mixed = { warnings: warnings.slice(0, 1), visits: [visits[0], { ...visits[1], mark: null }] }
  const text = withAccess(mixed)
  expect(read(text).routeInfo?.[0]?.map?.private_access).toEqual(mixed)
  for (const invalid of [
    text.replace(',"mark":null', ''),
    text.replace('"mark":null', '"mark":0'),
    text.replace('"mark":0', '"mark":null'),
    text.replace('"leg":1', '"leg":2'),
    ...[[a, b, a], [a, a, b], [b, a, a], [b, a]].map(shape =>
      text.replace(JSON.stringify(legs[1]), JSON.stringify({ shape }))),
    withAccess({ ...mixed, warnings }),
    text.replace(JSON.stringify(legs[1]), JSON.stringify({ shape: [b, a, b, a, b] }))
      .replace(JSON.stringify(mixed.warnings), JSON.stringify([...mixed.warnings,
        { leg: 1, marked: [{ ...way, from: 2, to: 4 }] }])),
  ]) expect(() => read(invalid)).toThrow()
})

test('group boundaries and ordered members must agree with notices and flattened zones', () => {
  const additionalZones = [8, 10]
  const group = [{ ...route[0], additionalZones }, route[1]]
  const grouped = [{ ...visits[0], additionalZones }, visits[1]]
  const flat = [zones[0], ...additionalZones.map(id => ({ ...zones[0], id })), zones[1]]
  function decode(first: unknown, mapped = flat, stops = group) {
    const private_access = { warnings, visits: [first, grouped[1]] }
    return read(JSON.stringify({ ...report, routes: [stops], routeInfo: [{ ...info, map: { ...map, zones: mapped, private_access } }] }))
  }
  expect(decode(grouped[0]).routeInfo?.[0]?.map?.private_access?.visits).toEqual(grouped)
  for (const additionalZones of [undefined, [], [8], [10, 8], [8, 9], [8, 10, 11], null, '8']) {
    expect(() => decode({ ...visits[0], additionalZones })).toThrow()
  }
  expect(() => decode(grouped[0], [flat[0], flat[2], flat[1], flat[3]])).toThrow()
  expect(() => decode(grouped[0], flat, [...group].reverse())).toThrow()
  expect(() => read(withAccess({ warnings, visits: [{ ...visits[0], additionalZones: [] }, visits[1]] }))).toThrow()
})
