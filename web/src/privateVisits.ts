import { parseMarks, type Mark, type Point } from './journey'

type VisitZones = { zone: number; additionalZones?: number[] }

export type PrivateVisit = { zone: number; leg: number; vertex: number; mark: number | null }

export type PrivateAccess = {
  warnings: { leg: number; marked: Mark[] }[]
  visits: (VisitZones & PrivateVisit)[]
}

export function validateReserveVisit(access: PrivateAccess, legs: { shape: Point[] }[],
  zone: { id: number; stop: Point }, visit: PrivateVisit | undefined) {
  check(visit)
  validatePrivateAccess({ warnings: access.warnings, visits: [visit] }, legs, [zone], [{ zone: zone.id }])
  // The checked occurrence must be separate, even when another leg
  // passes the same point. Acceptance rechecks this exact binding.
  check(!access.visits.some(v => v.leg === visit.leg && v.vertex === visit.vertex))
}

function check(condition: unknown): asserts condition {
  if (!condition) throw new Error('Invalid private visits')
}

function fields(value: unknown, ...keys: string[]): asserts value is Record<string, unknown> {
  check(value && typeof value === 'object' && !Array.isArray(value) &&
    Object.keys(value).length === keys.length && keys.every(key => Object.hasOwn(value, key)))
}

function index(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0
}

// The ordinary map validator has already matched zones to the ordered report stops.
export function validatePrivateAccess(value: unknown, legs: { shape: Point[] }[],
  zones: { id: number; stop: Point }[], stops: VisitZones[], allowEmpty = false): asserts value is PrivateAccess {
  fields(value, 'warnings', 'visits')
  const { warnings, visits } = value
  check(Array.isArray(warnings) && warnings.length && Array.isArray(visits) &&
    (allowEmpty || visits.length) && visits.length === stops.length)
  const byLeg = new Map<number, Mark[]>()
  let previous = -1
  for (const warning of warnings) {
    fields(warning, 'leg', 'marked')
    const { leg, marked } = warning
    check(index(leg) && leg > previous && leg < legs.length)
    byLeg.set(leg, parseMarks(marked, legs[leg]!.shape))
    previous = leg
  }

  const seen = new Set<number>()
  let first = 0
  let lastLeg = -1
  let lastVertex = -1
  for (const [i, visit] of visits.entries()) {
    const expected = stops[i]!
    const extra = expected.additionalZones
    fields(visit, 'zone', 'leg', 'vertex', 'mark', ...(extra ? ['additionalZones'] : []))
    const { zone, additionalZones, leg, vertex, mark } = visit
    check(zone === expected.zone)
    if (extra) {
      check(Array.isArray(additionalZones) && additionalZones.length === extra.length &&
        extra.every((id, j) => additionalZones[j] === id))
    }
    const { stop } = zones[first]!
    for (const id of [expected.zone, ...extra ?? []]) {
      check(id <= 2147483647 && !seen.has(id))
      seen.add(id)
      first++
    }
    check(index(leg) && leg < legs.length && index(vertex) &&
      (leg > lastLeg || (leg === lastLeg && vertex > lastVertex)))
    const shape = legs[leg]!.shape
    check(vertex > 0 && vertex < shape.length - 1)
    const marks = byLeg.get(leg)
    if (marks) {
      check(index(mark))
      const way = marks[mark]
      check(way?.kind === 'way' && way.from < vertex && vertex < way.to)
      check(marks.every((m, j) => j === mark || vertex < m.from || vertex > m.to))
    } else {
      check(mark === null)
    }
    const point = shape[vertex]!
    check(point.latitude === stop.latitude && point.longitude === stop.longitude)
    for (const p of [shape[vertex - 1]!, shape[vertex + 1]!]) {
      check(p.latitude !== stop.latitude || p.longitude !== stop.longitude)
    }
    lastLeg = leg
    lastVertex = vertex
  }
}
