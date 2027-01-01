import { afterEach, expect, test, vi } from 'vitest'
import { parse } from './StopReview'
import { stoppingNotice } from './useStopEditor'
import { editReview, ReviewUnavailableError, verifyPrivateReview } from './zoneReview'

const signal = new AbortController().signal
const reject = { action: 'reject', zone: 7, requestReserve: true } as const
const accept = { action: 'accept', zone: 8 } as const
const media = 'application/vnd.turfgps.private-review+json'
const headers = { 'Content-Type': media }
const point = (longitude: number) => ({ latitude: 57, longitude })
const bound = { coordinateBorderline: true, stoppingUnverified: true, upperBoundSeconds: '2.1' }

function fixture(clean = false) {
  const legs = [{ shape: [0, 1, 2, 3, 4].map(point) }, { shape: [4, 5, 6].map(point) }]
  const warnings = [{ leg: 0, marked: [{ kind: 'way', osm_type: 'w', osm_id: '9', from: 1, to: 4 }] }]
  const visit = { zone: 7, leg: 0, vertex: 2, mark: 0 }
  const privateVisit = clean ? { zone: 8, leg: 1, vertex: 1, mark: null } : { ...visit, zone: 8, vertex: 3 }
  const zone = (id: number, stop: ReturnType<typeof point>) => ({ id, name: String(id), ...stop, stop })
  const proposal = { ...bound, zone: zone(8, point(clean ? 5 : 3)), privateVisit, requiresWalk: false }
  const review = { token: 'A'.repeat(43), revision: 0, removed: 0, suggested: 0, canUndo: false, routes: [true] }
  const info = { stretch: false, zoneDataStale: false }
  const empty = { legs, zones: [], private_access: { warnings, visits: [] } }
  const initial = parse(JSON.stringify({
    routes: [[{ zone: 7, notices: [] }]], candidateLimitNotice: '', review,
    routeInfo: [{ ...info, additionalTimeSeconds: '10', map: {
      legs, zones: [zone(7, point(2))], private_access: { warnings, visits: [visit] },
    } }],
  }), 'service', undefined, 'review')
  const pending = {
    routes: [[]], candidateLimitNotice: '', review: { ...review, revision: 1, removed: 7, canUndo: true, reserve: proposal },
    routeInfo: [{ ...info, additionalTimeSeconds: '0', map: empty }],
  }
  const accepted = {
    routes: [[{ zone: 8, notices: [stoppingNotice], reserve: bound }]], candidateLimitNotice: '',
    review: { ...review, revision: 2, canUndo: true },
    routeInfo: [{ ...info, additionalTimeRangeSeconds: { lower: '0', upper: '2.1' }, map: {
      legs, zones: [proposal.zone], private_access: { warnings, visits: [privateVisit] },
    } }],
  }
  const restored = { ...pending, review: { ...review, revision: 3 } }
  return { initial, pending, accepted, restored, proposal, legs }
}

function responses(...values: unknown[]) {
  const post = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(async () => {
    const value = values.shift()
    return value instanceof Response ? value : Response.json(value, { headers })
  })
  vi.stubGlobal('fetch', post)
  return post
}
afterEach(() => { vi.unstubAllGlobals() })

test.each([true, false])('binds proposal, acceptance, verification and Undo (clean %s)', async clean => {
  const { initial, pending, accepted, restored, proposal } = fixture(clean)
  const verify = () => new Response(null, { status: 204, headers })
  const post = responses(pending, verify(), accepted, verify(), restored)
  const offered = await editReview(initial, 0, reject, signal)
  expect(offered.review?.reserve?.privateVisit).toEqual(proposal.privateVisit)
  await verifyPrivateReview(offered, signal)
  const chosen = await editReview(offered, 0, accept, signal)
  expect(chosen).toMatchObject(accepted)
  await verifyPrivateReview(chosen, signal)
  expect(await editReview(chosen, 0, { action: 'undo' }, signal, { report: offered, route: 0 })).toMatchObject(restored)
  for (const [, init] of post.mock.calls) {
    const types = new Headers(init.headers).get('Accept')!.split(', ')
    for (const name of ['private-review', 'private-visits', 'review', 'walk-distance', 'reserve']) {
      expect(types).toContain('application/vnd.turfgps.' + name + '+json')
    }
  }
})

test('withholds incomplete, ambiguous or unsolicited evidence', async () => {
  const { initial, pending, proposal } = fixture()
  responses(pending)
  await expect(editReview(initial, 0, { action: 'reject', zone: 7 }, signal)).rejects.toThrow()
  for (const privateVisit of [undefined, null, ...[{ mark: undefined }, { mark: null }, { zone: 9 }, { vertex: 2 },
    { leg: 1 }, { additionalZones: [] }].map(change => ({ ...proposal.privateVisit, ...change }))]) {
    responses({ ...pending, review: { ...pending.review, reserve: { ...proposal, privateVisit } } })
    await expect(editReview(initial, 0, reject, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  }
  for (const requiresWalk of [undefined, true]) {
    responses({ ...pending, review: { ...pending.review, reserve: { ...proposal, requiresWalk } } })
    await expect(editReview(initial, 0, reject, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  }
})

test('a later clean visit to the same point cannot replace the marked occurrence on acceptance', async () => {
  const { initial, pending, accepted, legs } = fixture()
  legs[1]!.shape[1] = point(3)
  initial.routeInfo![0]!.map!.legs = legs
  const repeated = parse(JSON.stringify({ ...initial, source: undefined, reasons: undefined }), 'service', undefined, 'review')
  const changed = structuredClone(accepted)
  Object.assign(changed.routeInfo[0]!.map.private_access.visits[0]!, { leg: 1, vertex: 1, mark: null })
  responses(pending, changed, accepted)
  const offered = await editReview(repeated, 0, reject, signal)
  await expect(editReview(offered, 0, accept, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  expect(await editReview(offered, 0, accept, signal)).toMatchObject(accepted)
})

test('rejects downgraded acceptance, drift and a second reserve', async () => {
  const { initial, pending, accepted, proposal } = fixture()
  responses(pending, Response.json(accepted), { ...accepted, review: { ...accepted.review, reserve: proposal } })
  const offered = await editReview(initial, 0, reject, signal)
  for (let i = 0; i < 2; i++) await expect(editReview(offered, 0, accept, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  accepted.routeInfo[0]!.map.private_access.warnings[0]!.marked[0]!.osm_id = '10'
  responses(accepted)
  await expect(editReview(offered, 0, accept, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
})

test('only the checked rejection result can accept, and hiding it preserves Undo', async () => {
  const { initial, pending } = fixture()
  const { routes, routeInfo, candidateLimitNotice, review } = initial
  const post = responses(pending, { routes, routeInfo, candidateLimitNotice, review: { ...review, revision: 2 } })
  const offered = await editReview(initial, 0, reject, signal)
  await expect(editReview({ ...offered }, 0, accept, signal)).rejects.toBeInstanceOf(ReviewUnavailableError)
  expect(post).toHaveBeenCalledTimes(1)
  const reverted = await editReview(offered, 0, { action: 'undo' }, signal, { report: initial, route: 0 })
  expect(reverted.routes).toEqual(initial.routes)
  expect(new Headers(post.mock.calls[1]![1].headers).get('Accept')).toContain('reserve+json')
})

test('removing an accepted reserve and restoring it require reserve media even without fresh opt-in', async () => {
  const { initial, pending, accepted, restored } = fixture()
  const removed = { ...restored, review: { ...restored.review, removed: 8, canUndo: true } }
  const back = { ...accepted, review: { ...restored.review, revision: 4 } }
  const post = responses(pending, accepted, removed, back)
  const offered = await editReview(initial, 0, reject, signal)
  const chosen = await editReview(offered, 0, accept, signal)
  const empty = await editReview(chosen, 0, { action: 'reject', zone: 8 }, signal)
  expect(await editReview(empty, 0, { action: 'undo' }, signal, { report: chosen, route: 0 })).toMatchObject(back)
  for (const [, init] of post.mock.calls) expect(new Headers(init.headers).get('Accept')).toContain('reserve+json')
})
