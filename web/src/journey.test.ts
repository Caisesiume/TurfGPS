import { afterEach, expect, it, vi } from 'vitest'
import { apiBaseUrl } from './api'
import { fetchJourney } from './journey'

const origin = { latitude: 58, longitude: 15 }
const via = { latitude: 58.2, longitude: 15.4 }
const destination = { latitude: 59, longitude: 16 }
const input = { origin, destination }
const signal = new AbortController().signal
const way = { kind: 'way', osm_type: 'w', osm_id: 73, from: 0, to: 1 }
const gate = { kind: 'barrier', osm_type: 'n', osm_id: 77, from: 0, to: 1, at: via }
const shape = [origin, destination]
const plain = { shape, warned: false }
const warned = { shape, warned: true, marked: [way, gate] }
const route = { locations: shape, zone_data_stale: false, legs: [warned] }
const raw = JSON.stringify(route)

function respond(body: string, status = 200, type = 'application/json') {
  const post = vi.fn().mockResolvedValue(new Response(body, { status, headers: { 'Content-Type': type } }))
  vi.stubGlobal('fetch', post)
  return post
}

afterEach(() => { vi.unstubAllGlobals() })

it('binds ordered legs to a snapshot while retaining snapped shapes and exact feature IDs', async () => {
  const next = { latitude: 58.6, longitude: 15.8 }
  const trip = { origin: { ...origin }, intermediates: [{ ...via }, next], destination }
  const data = {
    locations: [origin, via, next, destination], zone_data_stale: true,
    legs: [
      { ...plain, shape: [origin, via] },
      { ...warned, shape: [{ ...via, longitude: 15.40001 }, next] },
      { ...plain, shape: [next, destination] },
    ],
  }
  const post = respond(JSON.stringify(data).replace('73', '9000000000000000001').replace('77', '9223372036854775807'))
  const pending = fetchJourney(trip, signal, '2')
  trip.origin.latitude++
  trip.intermediates[0]!.longitude++
  trip.intermediates.reverse()
  const result = await pending
  expect(post).toHaveBeenCalledWith(`${apiBaseUrl}/journeys`, expect.objectContaining({
    method: 'POST', signal, credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer',
    headers: { 'Content-Type': 'application/json' },
  }))
  expect(JSON.parse(post.mock.calls[0]![1].body)).toEqual({
    ...input, intermediates: [via, next], additional_time_seconds: 120,
  })
  expect(result).toEqual({ ...data, legs: [
    data.legs[0],
    { ...data.legs[1], marked: [
      { ...way, osm_id: '9000000000000000001' }, { ...gate, osm_id: '9223372036854775807' },
    ] },
    data.legs[2],
  ] })
})

it('rejects reordered intermediate destinations', async () => {
  respond(JSON.stringify({ ...route, locations: [origin, destination, via, destination], legs: [plain, warned, plain] }))
  await expect(fetchJourney({ ...input, intermediates: [via, destination] }, signal, '2')).rejects.toThrow()
})

it.each([
  null, { ...route, extra: true }, { ...route, zone_data_stale: undefined },
  { ...route, locations: [origin, { ...destination, latitude: 59.000000001 }] },
  { ...route, legs: [] }, { ...route, legs: [plain, warned] },
  ...[
    { ...warned, shape: [origin, origin, destination] },
    { ...warned, marked: [way, way] },
    { ...warned, shape: [origin, via, destination], marked: [{ ...way, from: 1, to: 2 }, gate] },
    { shape }, { ...plain, warned: 0 }, { ...plain, marked: [] }, { ...plain, warning: true },
    { ...warned, warned: false }, { shape, warned: true }, { ...warned, marked: [] },
    { ...plain, shape: [origin] }, { ...plain, shape: [origin, { ...via, longitude: 181 }] },
    ...[
      null, { ...way, kind: 'area' }, { ...way, osm_type: 'n' }, { ...way, at: via },
      { ...way, from: -1 }, { ...way, from: 0.1 }, { ...way, to: 0 }, { ...way, to: 2 },
      { ...gate, at: undefined }, { ...gate, at: { ...via, latitude: 91 } },
      { ...gate, osm_type: 'w' }, { ...gate, unknown: true },
    ].map(mark => ({ ...warned, marked: [mark] })),
  ].map(leg => ({ ...route, legs: [leg] })),
].map(data => JSON.stringify(data)).concat([
  '{', raw.replace('"warned":true', '"warned":false,"warned":true'),
  ...['0', '-1', '1.0', '1e2', '"73"', '9223372036854775808'].map(id => raw.replace('73', id)),
]))('rejects malformed or inconsistent payload %#', async body => {
  respond(body)
  await expect(fetchJourney(input, signal, '2')).rejects.toThrow()
})

it.each([[422, 'application/json'], [502, 'application/json'], [200, 'text/plain']] as const)(
  'never substitutes a route on %i %s', async (status, type) => {
    const post = respond(raw, status, type)
    await expect(fetchJourney(input, signal, '2')).rejects.toThrow()
    expect(post).toHaveBeenCalledTimes(1)
  },
)

it('accepts a direct unmarked drive without inferring any warnings', async () => {
  const clean = { ...route, legs: [plain] }
  respond(JSON.stringify(clean))
  await expect(fetchJourney(input, signal, '2')).resolves.toEqual(clean)
})

it('preserves the same crossing on different legs and decodes escaped ID keys', async () => {
  const data = {
    ...route, locations: [origin, via, destination],
    legs: [[origin, via], [via, destination]].map(shape => ({ shape, warned: true, marked: [gate] })),
  }
  respond(JSON.stringify(data).replaceAll('osm_id', 'osm\\u005fid'))
  const result = await fetchJourney({ ...input, intermediates: [via] }, signal, '2')
  expect(result.legs.map(leg => leg.marked)).toEqual([[{ ...gate, osm_id: '77' }], [{ ...gate, osm_id: '77' }]])
})

it('rejects invalid coordinates before sending a request', async () => {
  const post = respond(raw)
  await expect(fetchJourney({ ...input, origin: { ...origin, latitude: NaN } }, signal, '2')).rejects.toThrow()
  expect(post).not.toHaveBeenCalled()
})

it('posts exact decimal seconds as a JSON number', async () => {
  const post = respond(raw)
  await fetchJourney(input, signal, '1,500000000000000001')
  expect(post.mock.calls[0]![1].body).toContain('"additional_time_seconds":90.00000000000000006}')
})

it.each([undefined, '', '  ', '0', '0.00', '-1', '1e3', '1.2.3'])('rejects missing or invalid minutes %s before fetch', async minutes => {
  const post = respond(raw)
  await expect(fetchJourney(input, signal, minutes as string)).rejects.toThrow()
  expect(post).not.toHaveBeenCalled()
})
