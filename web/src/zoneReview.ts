import { apiBaseUrl, recommendationHeaders } from './api'
import type { Point } from './journey'
import { parseReviewEdit, type parse, type RouteGeometry } from './StopReview'

export type { Review } from './StopReview'
export type ReviewAction = { action: 'reject'; zone: number; requestReserve?: true } | { action: 'undo' }
type Report = ReturnType<typeof parse>
type Snapshot = { report: Report; route: number }

const replan = 'Could not verify this change. Replan your journey to review zones again.'

export class ReviewUnavailableError extends Error {}

function sameDrive(a: RouteGeometry, b: RouteGeometry) {
  const locations = a.locations ?? []
  if (locations.length !== (b.locations?.length ?? 0) ||
    locations.some((p, i) => p.latitude !== b.locations![i]!.latitude || p.longitude !== b.locations![i]!.longitude) ||
    JSON.stringify(a.placed_stop_indices) !== JSON.stringify(b.placed_stop_indices)) return false
  return a.legs.length === b.legs.length && a.legs.every(({ shape }, i) => {
    const other = b.legs[i]!.shape
    return shape.length === other.length && shape.every((point, j) =>
      point.latitude === other[j]!.latitude && point.longitude === other[j]!.longitude)
  })
}

// Compare visits in order, ignoring only the one changed zone on each side.
// Use numeric tuples so JSON member order cannot change a checked walk.
function visits(report: Report, route: number, omit = 0) {
  const coordinates = ({ latitude, longitude }: Point) => [latitude, longitude]
  const zones = report.routeInfo![route]!.map!.zones
  let index = 0
  return report.routes[route]!.flatMap(visit => {
    const kept = [visit.zone, ...visit.additionalZones ?? []].flatMap(id => {
      const zone = zones[index++]!
      return id === omit ? [] : [[id, zone.name, coordinates(zone), coordinates(zone.stop),
        zone.walk?.outbound.map(coordinates), zone.walk?.return.map(coordinates),
        zone.walk?.outbound_metres, zone.walk?.return_metres]]
    })
    return kept.length ? [{ kept, notices: visit.notices }] : []
  })
}

function matchesRejection(before: Report, route: number, after: Report, removed: number) {
  const review = after.review!
  const original = before.routeInfo![route]!.map!
  const updated = after.routeInfo![0]!.map!
  return review.removed === removed && review.canUndo &&
    original.zones.some(zone => zone.id === removed) &&
    !original.zones.some(zone => zone.id === review.suggested) &&
    sameDrive(original, updated) &&
    before.candidateLimitNotice === after.candidateLimitNotice &&
    before.routeInfo![route]!.zoneDataStale === after.routeInfo![0]!.zoneDataStale &&
    JSON.stringify(visits(before, route, removed)) === JSON.stringify(visits(after, 0, review.suggested))
}

function validSnapshot(current: Report, snapshot: Snapshot) {
  const { report, route } = snapshot
  const previous = report.review
  const review = current.review!
  return report.source === 'service' && previous?.token === review.token &&
    previous.revision + 1 === review.revision && Number.isInteger(route) && previous.routes[route] &&
    matchesRejection(report, route, current, review.removed)
}

export async function editReview(report: Report, route: number, action: ReviewAction, signal: AbortSignal,
  undo?: Snapshot): Promise<Report> {
  let map: RouteGeometry
  let token: string
  let revision: number
  let response: Response
  const requestReserve = action.action === 'reject' && action.requestReserve === true
  try {
    const review = report.review
    const selected = report.routeInfo?.[route]?.map
    if (signal.aborted || report.source !== 'service' || !review || !selected || !Number.isInteger(route) ||
      !review.routes[route] || (action.action === 'reject'
        ? !selected.zones.some(zone => zone.id === action.zone)
        : action.action !== 'undo' || !review.canUndo || !undo || !validSnapshot(report, undo))) {
      throw new Error()
    }
    map = selected
    token = review.token
    revision = review.revision
    const body = { token, revision, route, action: action.action, zone: action.action === 'reject' ? action.zone : undefined }
    const headers = requestReserve ? {
      ...recommendationHeaders, Accept: recommendationHeaders.Accept + ', application/vnd.turfgps.reserve+json',
    } : recommendationHeaders
    response = await fetch(apiBaseUrl + '/recommendations/review', {
      method: 'POST', headers, body: JSON.stringify(body),
      signal, credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer',
    })
  } catch {
    throw new Error(replan)
  }
  switch (response.status) {
    case 409: throw new ReviewUnavailableError('This review has changed. Replan your journey.')
    case 410: throw new ReviewUnavailableError('This review has expired. Replan your journey.')
    case 422: throw new Error('The service could not verify a safe change. Your route is unchanged.')
    case 504: throw new Error('The change timed out. Replan your journey to review zones again.')
    case 200: break
    default: throw new Error(replan)
  }
  // Never surface a response body, JSON parser excerpt or transport error.
  try {
    if (response.headers.get('Content-Type')?.split(';')[0] !== 'application/json') throw new Error()
    const next = parseReviewEdit(await response.text(), map, requestReserve ? 'reserve' : 'legacy')
    const result = next.review!
    if (signal.aborted || result.token !== token || result.revision !== revision + 1) throw new Error()
    if (action.action === 'reject') {
      if (!matchesRejection(report, route, next, action.zone)) throw new Error()
    } else {
      const { report: previous, route: index } = undo!
      const before = previous.routeInfo![index]!
      const restored = next.routeInfo![0]!
      if (result.canUndo || result.routes[0] !== previous.review!.routes[index] ||
        next.candidateLimitNotice !== previous.candidateLimitNotice ||
        before.stretch !== restored.stretch || before.additionalTimeSeconds !== restored.additionalTimeSeconds ||
        before.zoneDataStale !== restored.zoneDataStale || !sameDrive(before.map!, restored.map!) ||
        JSON.stringify(visits(previous, index)) !== JSON.stringify(visits(next, 0))) throw new Error()
    }
    return next
  } catch {
    throw new Error(replan)
  }
}
