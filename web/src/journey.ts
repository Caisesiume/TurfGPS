import { apiBaseUrl, seconds } from './api'

export type Point = { latitude: number; longitude: number }
export type Mark = {
  kind: 'way' | 'barrier'
  osm_type: string
  osm_id: string
  from: number
  to: number
  at?: Point
}
export type Leg = { shape: Point[]; warned: boolean; marked?: Mark[] }
export type Journey = { locations: Point[]; legs: Leg[]; zone_data_stale: boolean; placed_stop_indices?: number[] }
export type Placement = { after: number; at: Point; accessConfirmedAt: Point }
export type Input = { origin: Point; destination: Point; intermediates?: readonly Point[]; placements?: Placement[] }

function check(valid: unknown): asserts valid {
  if (!valid) throw new Error('Invalid journey')
}

// No valid field name or string value contains a colon. Count object
// members before and after parsing so even escaped duplicate keys fail.
function decode(text: string): unknown {
  let members = 0
  const result: unknown = JSON.parse(text, (key, value: unknown, context?: { source?: string }) => {
    if (value && typeof value === 'object' && !Array.isArray(value)) members += Object.keys(value).length
    // The only numeric array elements in a journey are placed_stop_indices.
    if (key === 'osm_id' || key === 'from' || key === 'to' || (typeof value === 'number' && /^\d+$/.test(key))) {
      // The Go encoder writes integer tokens. Never recover an ID from
      // the rounded Number supplied to the reviver.
      const token = context?.source
      check(typeof value === 'number' && token && /^\d+$/.test(token))
      if (key === 'osm_id') {
        check(token.length <= 19 && token !== '0' && BigInt(token) <= 9223372036854775807n)
        return token
      }
    }
    return value
  })
  check(members === text.split(':').length - 1)
  return result
}

function record(value: unknown): asserts value is Record<string, unknown> {
  check(value && typeof value === 'object' && !Array.isArray(value))
}

function fields(value: unknown, ...keys: string[]): asserts value is Record<string, unknown> {
  record(value)
  check(Object.keys(value).length === keys.length && keys.every(key => Object.hasOwn(value, key)))
}

function point(value: unknown): Point {
  fields(value, 'latitude', 'longitude')
  const { latitude, longitude } = value
  check(typeof latitude === 'number' && Math.abs(latitude) <= 90)
  check(typeof longitude === 'number' && Math.abs(longitude) <= 180)
  return { latitude, longitude }
}

function same(a: Point, b: Point) {
  return a.latitude === b.latitude && a.longitude === b.longitude
}

function index(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0
}

function leg(value: unknown): Leg {
  record(value)
  const { warned } = value
  check(typeof warned === 'boolean')
  fields(value, 'shape', 'warned', ...(warned ? ['marked'] : []))
  check(Array.isArray(value.shape) && value.shape.length >= 2)
  const shape = value.shape.map(point)
  if (!warned) return { shape, warned }

  return { shape, warned, marked: parseMarks(value.marked, shape) }
}

export function parseMarks(marked: unknown, shape: Point[]): Mark[] {
  check(Array.isArray(marked) && marked.length > 0)
  // stretches() emits features in first-edge order and merges adjacent
  // edges of one feature. Different features may overlap.
  let previous = 0
  const ends = new Map<string, number>()
  return marked.map((item: unknown): Mark => {
    record(item)
    const barrier = item.kind === 'barrier'
    fields(item, 'kind', 'osm_type', 'osm_id', 'from', 'to', ...(barrier ? ['at'] : []))
    const { kind, osm_type, osm_id, from, to } = item
    check((kind === 'way' && osm_type === 'w') || (kind === 'barrier' && osm_type === 'n'))
    check(typeof osm_id === 'string' && /^[1-9]\d{0,18}$/.test(osm_id) && BigInt(osm_id) <= 9223372036854775807n)
    check(index(from) && index(to) && from < to && to < shape.length)
    if (kind === 'way') {
      // A collapsed band would hide the warning on the map.
      let i = from
      while (i < to && same(shape[i]!, shape[i + 1]!)) i++
      check(i < to)
    }
    const feature = osm_type + osm_id
    check(from >= previous && from > (ends.get(feature) ?? -1))
    previous = from
    ends.set(feature, to)
    const mark = { kind, osm_type, osm_id, from, to } satisfies Mark
    return barrier ? { ...mark, at: point(item.at) } : mark
  })
}

export function journeyRequest(input: Input) {
  const origin = point(input.origin)
  const destination = point(input.destination)
  check(input.intermediates === undefined || Array.isArray(input.intermediates))
  const intermediates = input.intermediates === undefined ? [] : [...input.intermediates].map(point)
  const { placements = [] } = input
  check(Array.isArray(placements))
  const locations = [origin]
  const indices: number[] = []
  let preceding = 0
  const placed_stops = [...placements].map(stop => {
    fields(stop, 'after', 'at', 'accessConfirmedAt')
    const { after } = stop
    check(index(after) && after >= preceding && after <= intermediates.length)
    const at = point(stop.at)
    const access_confirmed_at = point(stop.accessConfirmedAt)
    check(same(at, access_confirmed_at))
    // After counts intermediate destinations only. Ties keep request order.
    while (preceding < after) locations.push(intermediates[preceding++]!)
    indices.push(locations.length)
    locations.push(at)
    return { after, at, access_confirmed_at }
  })
  locations.push(...intermediates.slice(preceding), destination)
  const request = {
    origin, destination, intermediates: intermediates.length ? intermediates : undefined,
    placed_stops: placed_stops.length ? placed_stops : undefined,
  }
  // Only locations echo the request exactly. Routed endpoints may snap.
  function checkEcho(echoed: unknown, roles: unknown) {
    check(Array.isArray(echoed) && echoed.length === locations.length)
    check(locations.every((p, i) => same(p, point(echoed[i]))))
    if (indices.length) {
      check(Array.isArray(roles) && roles.length === indices.length)
      check(indices.every((expected, i) => roles[i] === expected))
    }
  }
  return { request, locations, indices, checkEcho }
}

export async function fetchJourney(input: Input, signal: AbortSignal, minutes: string): Promise<Journey> {
  check(typeof minutes === 'string')
  const budget = seconds(minutes)
  check(budget)
  const { request, locations, indices, checkEcho } = journeyRequest(input)
  const body = JSON.stringify(request)
  const response = await fetch(`${apiBaseUrl}/journeys`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: `${body.slice(0, -1)},"additional_time_seconds":${budget}}`,
    signal, credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer',
  })
  check(response.status === 200 && response.headers.get('Content-Type')?.split(';')[0] === 'application/json')
  const data = decode(await response.text())
  fields(data, 'locations', 'legs', 'zone_data_stale', ...(indices.length ? ['placed_stop_indices'] : []))
  const { locations: echoed, legs, zone_data_stale, placed_stop_indices } = data
  check(typeof zone_data_stale === 'boolean')
  checkEcho(echoed, placed_stop_indices)
  check(Array.isArray(legs) && legs.length === locations.length - 1)
  const journey: Journey = { locations, legs: legs.map(leg), zone_data_stale }
  if (indices.length) journey.placed_stop_indices = indices
  return journey
}
