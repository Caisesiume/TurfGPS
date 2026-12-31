import { parseMarks, type Mark, type Point } from './journey'

export type PrivateAccess = {
  warnings: { leg: number; marked: Mark[] }[]
  visits: { zone: number; leg: number; vertex: number; mark: number }[]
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
  zones: { id: number; stop: Point }[]): asserts value is PrivateAccess {
  fields(value, 'warnings', 'visits')
  const { warnings, visits } = value
  check(Array.isArray(warnings) && warnings.length && Array.isArray(visits) &&
    visits.length && visits.length === zones.length)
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
  let lastLeg = -1
  let lastVertex = -1
  for (const [i, visit] of visits.entries()) {
    fields(visit, 'zone', 'leg', 'vertex', 'mark')
    const { zone, leg, vertex, mark } = visit
    const { id, stop } = zones[i]!
    check(zone === id && id <= 2147483647 && !seen.has(id))
    check(index(leg) && index(vertex) && index(mark) &&
      (leg > lastLeg || (leg === lastLeg && vertex > lastVertex)))
    const marks = byLeg.get(leg)
    check(marks)
    const way = marks[mark]
    check(way?.kind === 'way' && way.from < vertex && vertex < way.to)
    check(marks.every((m, j) => j === mark || vertex < m.from || vertex > m.to))
    const shape = legs[leg]!.shape
    const point = shape[vertex]!
    check(point.latitude === stop.latitude && point.longitude === stop.longitude)
    for (const p of [shape[vertex - 1]!, shape[vertex + 1]!]) {
      check(p.latitude !== stop.latitude || p.longitude !== stop.longitude)
    }
    seen.add(id)
    lastLeg = leg
    lastVertex = vertex
  }
}
