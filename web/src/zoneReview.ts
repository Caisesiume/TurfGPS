import { apiBaseUrl, privateReviewHeaders, privateReviewMedia, recommendationHeaders, reserveMedia } from './api'
import { stoppingNotice } from './useStopEditor'
import type { Point } from './journey'
import { checkedPrivateReview, parseReviewEdit, type MapZone, type parse, type RouteGeometry } from './StopReview'

export type { Review } from './StopReview'
export type ReviewAction = { action: 'reject'; zone: number; requestReserve?: true } | { action: 'accept'; zone: number } | { action: 'undo' }
type Report = ReturnType<typeof parse>
type Snapshot = { report: Report; route: number }

const replan = 'Could not verify this change. Replan your journey to review zones again.'

export class ReviewUnavailableError extends Error {}

// Bind Undo to the prior review without retaining a chain of route geometries.
const privateUndo = new WeakMap<Report, Report['review']>()

function reviewHeaders(isPrivate: boolean, reserve: boolean) {
  const headers = isPrivate ? privateReviewHeaders : recommendationHeaders
  return reserve ? { ...headers, Accept: headers.Accept + ', ' + reserveMedia } : headers
}

function hasReserve(report: Report, route: number) {
  return !!report.review?.reserve || !!report.routeInfo?.[route]?.additionalTimeRangeSeconds
}

function warnings(map: RouteGeometry) {
  return map.private_access?.warnings.map(({ leg, marked }) => [
    leg, marked.map(({ kind, osm_type, osm_id, from, to, at }) =>
      [kind, osm_type, osm_id, from, to, at?.latitude, at?.longitude]),
  ])
}

function sameDrive(a: RouteGeometry, b: RouteGeometry) {
  const locations = a.locations ?? []
  if (JSON.stringify(warnings(a)) !== JSON.stringify(warnings(b)) ||
    locations.length !== (b.locations?.length ?? 0) ||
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
function zoneIdentity(zone: MapZone, allowRepricing = false) {
  const facts = zone.facts
  const coordinates = ({ latitude, longitude }: Point) => [latitude, longitude]
  return [zone.id, zone.name, coordinates(zone), coordinates(zone.stop),
    zone.walk?.outbound.map(coordinates), zone.walk?.return.map(coordinates),
    zone.walk?.outbound_metres, zone.walk?.return_metres,
    facts?.takeoverPoints, facts?.pointsPerHour, facts?.typeId, allowRepricing ? undefined : facts?.additionalTimeSeconds]
}

function sharedVisit(report: Report, route: number, id?: number) {
  if (!id) return []
  const visit = report.routes[route]!.find(v => v.zone === id || v.additionalZones?.includes(id))
  return visit?.additionalZones ? [visit.zone, ...visit.additionalZones] : []
}

function visits(report: Report, route: number, omit?: number, repriced?: ReadonlySet<number>) {
  const { zones, private_access } = report.routeInfo![route]!.map!
  let index = 0
  return report.routes[route]!.flatMap((visit, i) => {
    const proof = private_access?.visits[i]
    const kept = [visit.zone, ...visit.additionalZones ?? []].flatMap(id => {
      const zone = zones[index++]!
      return id === omit ? [] : [zoneIdentity(zone, repriced?.has(id))]
    })
    return kept.length ? [{ kept, proof: proof && [proof.leg, proof.vertex, proof.mark], notices: visit.notices, bound: visit.reserve?.upperBoundSeconds }] : []
  })
}

function matchesRejection(before: Report, route: number, after: Report, removed: number) {
  const review = after.review!
  const original = before.routeInfo![route]!.map!
  const updated = after.routeInfo![0]!.map!
  // Only visits losing or gaining a member can reprice their remaining zones.
  const repriced = new Set([...sharedVisit(before, route, removed), ...sharedVisit(after, 0, review.suggested)])
  return review.removed === removed && review.canUndo &&
    original.zones.some(zone => zone.id === removed) &&
    !original.zones.some(zone => zone.id === review.suggested) &&
    sameDrive(original, updated) &&
    before.candidateLimitNotice === after.candidateLimitNotice &&
    before.routeInfo![route]!.zoneDataStale === after.routeInfo![0]!.zoneDataStale &&
    JSON.stringify(visits(before, route, removed, repriced)) === JSON.stringify(visits(after, 0, review.suggested, repriced))
}

function matchesAcceptance(before: Report, after: Report) {
  const proposal = before.review?.reserve
  if (!proposal) return false
  const original = before.routeInfo![0]!
  const updated = after.routeInfo![0]!
  const id = proposal.zone.id
  const added = updated.map!.zones.find(zone => zone.id === id)
  const index = after.routes[0]!.findIndex(visit => visit.zone === id)
  const stop = after.routes[0]![index]
  if (original.map!.private_access) {
    const proof = updated.map!.private_access?.visits[index]
    const expected = proposal.privateVisit
    if (!proof || !expected || proof.zone !== expected.zone || proof.leg !== expected.leg ||
      proof.vertex !== expected.vertex || proof.mark !== expected.mark) return false
  }
  return !!added && !original.map!.zones.some(zone => zone.id === id) &&
    JSON.stringify(zoneIdentity(added)) === JSON.stringify(zoneIdentity(proposal.zone)) &&
    stop?.reserve?.upperBoundSeconds === proposal.upperBoundSeconds && stop.notices.includes(stoppingNotice) &&
    updated.additionalTimeRangeSeconds?.lower === (original.additionalTimeRangeSeconds?.lower ?? original.additionalTimeSeconds) &&
    original.stretch === updated.stretch && original.zoneDataStale === updated.zoneDataStale &&
    before.candidateLimitNotice === after.candidateLimitNotice && sameDrive(original.map!, updated.map!) &&
    JSON.stringify(visits(before, 0)) === JSON.stringify(visits(after, 0, id))
}

function validSnapshot(current: Report, snapshot: Snapshot) {
  const { report, route } = snapshot
  const previous = report.review
  const review = current.review!
  if (checkedPrivateReview(current) && (!checkedPrivateReview(report) || privateUndo.get(current) !== previous)) return false
  return report.source === 'service' && previous?.token === review.token &&
    previous.revision + 1 === review.revision && Number.isInteger(route) && previous.routes[route] &&
    (review.removed ? matchesRejection(report, route, current, review.removed) :
      route === 0 && matchesAcceptance(report, current))
}

// Confirmation can follow a long idle period without an intervening edit.
// Check the retained revision at the service without renewing the session.
export async function verifyPrivateReview(report: Report, signal: AbortSignal): Promise<void> {
  try {
    if (signal.aborted || !checkedPrivateReview(report) || !report.review) throw new Error()
    const { token, revision } = report.review
    const response = await fetch(apiBaseUrl + '/recommendations/review', {
      method: 'POST', headers: reviewHeaders(true, hasReserve(report, 0)),
      body: JSON.stringify({ token, revision, route: 0, action: 'verify' }),
      signal, credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer',
    })
    if (signal.aborted || !checkedPrivateReview(report) || response.status !== 204 ||
      response.headers.get('Content-Type')?.split(';')[0] !== privateReviewMedia) throw new Error()
  } catch {
    throw new ReviewUnavailableError('Could not verify this route. Replan your journey before confirming.')
  }
}

export async function editReview(report: Report, route: number, action: ReviewAction, signal: AbortSignal,
  undo?: Snapshot): Promise<Report> {
  let map: RouteGeometry
  let token: string
  let revision: number
  let response: Response
  let isPrivate = !!report.routeInfo?.[route]?.map?.private_access
  let requestReserve: boolean
  try {
    isPrivate = checkedPrivateReview(report)
    if (action.action === 'accept' && (isPrivate !== !!report.review?.reserve?.privateVisit ||
      (isPrivate && !privateUndo.has(report)))) throw new Error()
    requestReserve = action.action === 'accept' || (action.action === 'reject' && action.requestReserve === true) ||
      (isPrivate && !!report.review?.reserve) ||
      !!report.routeInfo?.[route]?.additionalTimeRangeSeconds ||
      (action.action === 'undo' && !!undo && (isPrivate ? hasReserve(undo.report, undo.route) :
        !!undo.report.routeInfo?.[undo.route]?.additionalTimeRangeSeconds))
    const review = report.review
    const selected = report.routeInfo?.[route]?.map
    if (signal.aborted || report.source !== 'service' || !review || !selected || !Number.isInteger(route) ||
      !review.routes[route] || (action.action === 'reject'
        ? !selected.zones.some(zone => zone.id === action.zone)
        : action.action === 'accept' ? route !== 0 || !review.reserve || review.reserve.zone.id !== action.zone ||
          !!report.routeInfo?.[route]?.zoneDataStale
        : action.action !== 'undo' || !review.canUndo || !undo || !validSnapshot(report, undo))) {
      throw new Error()
    }
    map = selected
    token = review.token
    revision = review.revision
    const body = { token, revision, route, action: action.action, zone: action.action === 'undo' ? undefined : action.zone }
    const headers = reviewHeaders(isPrivate, requestReserve)
    response = await fetch(apiBaseUrl + '/recommendations/review', {
      method: 'POST', headers, body: JSON.stringify(body),
      signal, credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer',
    })
  } catch {
    // The server may have committed the edit before the connection failed.
    if (isPrivate) throw new ReviewUnavailableError(replan)
    throw new Error(replan)
  }
  switch (response.status) {
    case 409: throw new ReviewUnavailableError('This review has changed. Replan your journey.')
    case 410: throw new ReviewUnavailableError('This review has expired. Replan your journey.')
    case 422: throw new Error('The service could not verify a safe change. Your route is unchanged.')
    case 200: break
    default:
      if (isPrivate) throw new ReviewUnavailableError(replan)
      if (response.status === 504) throw new Error('The change timed out. Replan your journey to review zones again.')
      throw new Error(replan)
  }
  // Never surface a response body, JSON parser excerpt or transport error.
  try {
    if (response.headers.get('Content-Type')?.split(';')[0] !== (isPrivate ? privateReviewMedia : 'application/json')) throw new Error()
    const mode = isPrivate
      ? action.action === 'accept' ? 'private-accept' : requestReserve ? 'private-reserve' : 'private'
      : action.action === 'accept' ? 'accept' : requestReserve ? 'reserve' : 'legacy'
    const next = parseReviewEdit(await response.text(), map, mode)
    if (isPrivate && (!checkedPrivateReview(report) || (undo && !validSnapshot(report, undo)))) throw new Error()
    const result = next.review!
    if (signal.aborted || result.token !== token || result.revision !== revision + 1) throw new Error()
    if (action.action === 'reject') {
      if (!matchesRejection(report, route, next, action.zone)) throw new Error()
    } else if (action.action === 'accept') {
      if (!matchesAcceptance(report, next)) throw new Error()
    } else {
      const { report: previous, route: index } = undo!
      const before = previous.routeInfo![index]!
      const restored = next.routeInfo![0]!
      if (result.reserve || result.canUndo || result.routes[0] !== previous.review!.routes[index] ||
        next.candidateLimitNotice !== previous.candidateLimitNotice ||
        before.stretch !== restored.stretch || before.additionalTimeSeconds !== restored.additionalTimeSeconds ||
        before.additionalTimeRangeSeconds?.lower !== restored.additionalTimeRangeSeconds?.lower ||
        before.additionalTimeRangeSeconds?.upper !== restored.additionalTimeRangeSeconds?.upper ||
        before.zoneDataStale !== restored.zoneDataStale || !sameDrive(before.map!, restored.map!) ||
        JSON.stringify(visits(previous, index)) !== JSON.stringify(visits(next, 0))) throw new Error()
    }
    if (isPrivate && action.action !== 'undo') privateUndo.set(next, report.review)
    return next
  } catch {
    // A successful HTTP response may have advanced the review on the service.
    if (isPrivate || report.review?.reserve || report.routeInfo?.[route]?.additionalTimeRangeSeconds) {
      throw new ReviewUnavailableError(replan)
    }
    throw new Error(replan)
  }
}
