import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import RecommendedRoute from './RecommendedRoute'
import { parse } from './StopReview'
import { privateReviewMedia } from './api'
import privateRevisions from './testdata/private-review.json?raw'
import { editReview, ReviewUnavailableError, verifyPrivateReview } from './zoneReview'

type Report = ReturnType<typeof parse>

vi.mock('./zoneReview', async importOriginal => ({
  ...await importOriginal<typeof import('./zoneReview')>(), editReview: vi.fn(), verifyPrivateReview: vi.fn(),
}))

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.mocked(editReview).mockReset()
  vi.mocked(verifyPrivateReview).mockReset()
})

function report(ids: number[], revision = 0, removed = 0, suggested = 0): Report {
  const shape = [11, 11.01, 11.02, 11.03, 11.04, 11.05].map(longitude => ({ latitude: 57, longitude }))
  const zones = ids.map(id => {
    const stop = shape[id === 3 ? 4 : id]!
    return { id, name: ['Pier', 'Oak', 'Lake'][id - 1]!, ...stop, stop }
  })
  const marked = [{ kind: 'way' as const, osm_type: 'w' as const, osm_id: '13', from: 0, to: 3 }]
  const visits = ids.map(zone => zone === 3 ? { zone, leg: 1, vertex: 1, mark: null } : { zone, leg: 0, vertex: zone, mark: 0 })
  const legs = [{ shape: shape.slice(0, 4) }, { shape: shape.slice(3) }]
  const map = { legs, zones, private_access: { warnings: [{ leg: 0, marked }], visits } }
  return {
    source: 'service', reasons: undefined,
    routes: [ids.map(zone => ({ zone, notices: ['Check signs.'] }))],
    candidateLimitNotice: '',
    routeInfo: [{ map, stretch: false, zoneDataStale: false, additionalTimeSeconds: '0' }],
    review: { token: 'A'.repeat(43), routes: [true], revision, removed, suggested, canUndo: !!removed },
  }
}

const button = (name: RegExp) => screen.getByRole<HTMLButtonElement>('button', { name })
const useRoute = /Use this route/
const confirm = /I confirm taking/
const reject = /Suggest another.*Pier/

function groupedReport(revision = 0) {
  const data = report([1, 2, 3], revision)
  const map = data.routeInfo![0]!.map!
  map.zones[1]!.stop = map.zones[0]!.stop
  const group = { zone: 1, additionalZones: [2] }
  data.routes[0]!.splice(0, 2, { ...group, notices: ['Check signs.'] })
  map.private_access!.visits.splice(0, 2, { ...group, leg: 0, vertex: 1, mark: 0 })
  return data
}

test.each([1, 2])('rejects only private group member %i and restores the visit on Undo', async removed => {
  const initial = groupedReport()
  const shortened = report([3 - removed, 3], 1, removed)
  const map = shortened.routeInfo![0]!.map!
  map.zones[0]!.stop = initial.routeInfo![0]!.map!.zones[0]!.stop
  map.private_access!.visits[0]!.vertex = 1
  const restored = groupedReport(2)
  vi.mocked(editReview).mockResolvedValueOnce(shortened).mockResolvedValueOnce(restored)
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  const members = [/Suggest another instead of Pier at stop 1 \(1 of 2\)/, /Suggest another instead of Oak at stop 1 \(2 of 2\)/]
  const actions = [...members, /Suggest another instead of Lake at stop 2/]
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  fireEvent.click(button(useRoute))
  fireEvent.click(button(members[removed - 1]!))
  expect(editReview).toHaveBeenCalledWith(initial, 0, { action: 'reject', zone: removed }, expect.any(AbortSignal))
  for (const name of [...actions, confirm, /Back to review/]) expect(button(name).disabled).toBe(true)
  expect(await screen.findByText(/No replacement fits/)).toBeTruthy()
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  expect(button(removed === 1 ? /Suggest another.*Oak/ : reject).disabled).toBe(false)
  fireEvent.click(button(useRoute))
  fireEvent.click(button(/Undo/))
  expect(button(confirm).disabled).toBe(true)
  expect(await screen.findByText('Zone restored.')).toBeTruthy()
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  for (const name of actions) expect(button(name).disabled).toBe(false)
  vi.mocked(verifyPrivateReview).mockResolvedValueOnce(undefined)
  fireEvent.click(button(useRoute))
  fireEvent.click(button(confirm))
  expect(verifyPrivateReview).toHaveBeenCalledWith(restored, expect.any(AbortSignal))
  for (const name of actions) expect(button(name).disabled).toBe(true)
  expect(await screen.findByText('Route confirmed')).toBeTruthy()
  expect(screen.queryByRole('button', { name: /Suggest another|Undo/ })).toBeNull()
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  expect(screen.getByText('Pier, Oak')).toBeTruthy()
})

test('identical long names stay distinct and a read-only route has no rejection actions', () => {
  const data = groupedReport()
  const name = 'Långviksstrand'.repeat(5)
  for (const zone of data.routeInfo![0]!.map!.zones.slice(0, 2)) zone.name = name
  const { rerender } = render(<RecommendedRoute report={data} onEdit={vi.fn()} />)
  for (const member of [1, 2]) {
    const target = screen.getByRole('button', { name: `Suggest another instead of ${name} at stop 1 (${member} of 2)` })
    expect(target.textContent).toContain(`${name} (${member} of 2)`)
  }
  const locked = { ...data, review: { ...data.review!, routes: [false] } }
  rerender(<RecommendedRoute report={locked} onEdit={vi.fn()} />)
  expect(screen.queryByRole('button', { name: /Suggest another/ })).toBeNull()
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
})

test('an untouched private review that expires at final confirmation requires replanning', async () => {
  const initial = report([1])
  vi.mocked(verifyPrivateReview).mockRejectedValueOnce(new ReviewUnavailableError('This review has expired. Replan your journey.'))
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  fireEvent.click(button(useRoute))
  expect(verifyPrivateReview).not.toHaveBeenCalled()
  fireEvent.click(button(confirm))
  expect(verifyPrivateReview).toHaveBeenCalledWith(initial, expect.any(AbortSignal))
  expect(await screen.findByText(/review has expired/)).toBeTruthy()
  expect(screen.queryByText('Route confirmed')).toBeNull()
  expect(screen.queryByRole('button', { name: /I confirm taking|Use this route|Suggest another/ })).toBeNull()
  expect(button(/Back to edit/).disabled).toBe(false)
})

test.each([
  [410, true, /review has expired/],
  [410, false, /review has expired/],
  [409, true, /review has changed/],
  [200, false, /Could not verify this change/],
] as const)('terminal HTTP %i leaves only a report (confirmation open: %s)', async (status, open, message) => {
  const point = (longitude: number) => ({ latitude: 57, longitude })
  const initial = parse(JSON.stringify(JSON.parse(privateRevisions)[0]), 'service', {
    origin: point(11), intermediates: [point(11.004)], destination: point(11.008),
  }, 'review')
  const actual = await vi.importActual<typeof import('./zoneReview')>('./zoneReview')
  vi.mocked(editReview).mockImplementationOnce(actual.editReview)
  vi.stubGlobal('fetch', async (url: string) => url.endsWith('/recommendations/review')
    ? new Response('{', { status, headers: { 'Content-Type': privateReviewMedia } })
    : new Response(null, { status: 404 }))
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  if (open) fireEvent.click(button(useRoute))
  fireEvent.click(button(/Suggest another.*VisitPark/))
  expect(await screen.findByText(message)).toBeTruthy()
  const stale = screen.queryByRole('button', { name: confirm })
  if (stale) fireEvent.click(stale)
  expect(screen.queryByText('Route confirmed')).toBeNull()
  expect(screen.getByText(/This route can no longer be confirmed/)).toBeTruthy()
  expect(screen.queryAllByRole('button', { name: /Use this route|I confirm taking|Back to review|Suggest another|Undo/ })).toHaveLength(0)
  expect(screen.getByRole('list', { name: 'Route stops' }).textContent).toContain('VisitPark')
  expect(screen.getByText(/This route includes private property/)).toBeTruthy()
  expect(button(/Back to edit/).disabled).toBe(false)
})

test('a mixed private route locks consent while checking and resets the prompt on replacement', async () => {
  const initial = report([1, 3])
  let finish!: (value: Report) => void
  vi.mocked(editReview).mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  fireEvent.click(button(useRoute))
  fireEvent.click(button(reject))
  expect(editReview).toHaveBeenCalledWith(initial, 0, expect.objectContaining({ action: 'reject', zone: 1 }), expect.any(AbortSignal))
  expect(button(confirm).disabled).toBe(true)
  expect(button(/Suggest another.*Lake/).disabled).toBe(true)
  expect(screen.getByText('Checking alternatives…')).toBeTruthy()
  const replacement = report([2, 3], 1, 1, 2)
  finish(replacement)
  expect(await screen.findByText(/Suggested.*Oak/)).toBeTruthy()
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  fireEvent.click(button(useRoute))
  let verify!: () => void
  vi.mocked(verifyPrivateReview).mockReturnValueOnce(new Promise(resolve => { verify = resolve }))
  fireEvent.click(button(confirm))
  expect(verifyPrivateReview).toHaveBeenCalledWith(replacement, expect.any(AbortSignal))
  for (const name of [confirm, /Back to review/, /Undo/, /Suggest another.*Oak/]) {
    expect(button(name).disabled).toBe(true)
    fireEvent.click(button(name))
  }
  expect(editReview).toHaveBeenCalledTimes(1)
  expect(verifyPrivateReview).toHaveBeenCalledTimes(1)
  expect(screen.queryByText('Route confirmed')).toBeNull()
  verify()
  expect(await screen.findByText('Route confirmed')).toBeTruthy()
  expect(screen.queryByRole('button', { name: /Suggest another|Undo/ })).toBeNull()
})

test('last rejection retains warnings and undo through a retryable failure', async () => {
  const initial = report([1])
  const empty = report([], 1, 1)
  vi.mocked(editReview).mockResolvedValueOnce(empty).mockRejectedValueOnce(new Error('Try again.')).mockResolvedValueOnce(report([1], 2))
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  fireEvent.click(button(reject))
  expect(button(useRoute).disabled).toBe(true)
  expect(await screen.findByText(/No replacement fits/)).toBeTruthy()
  expect(document.activeElement).toBe(screen.getByRole('region', { name: 'Stops and route details' }))
  expect(screen.queryByRole('listitem')).toBeNull()
  expect(screen.getByLabelText('Private stretch 1')).toBeTruthy()
  expect(screen.getByText(/This route includes private property/)).toBeTruthy()
  fireEvent.click(button(/Undo/))
  expect(await screen.findByText('Try again.')).toBeTruthy()
  expect(button(useRoute).disabled).toBe(false)
  fireEvent.click(button(/Undo/))
  expect(await screen.findByText('Zone restored.')).toBeTruthy()
  expect(editReview).toHaveBeenLastCalledWith(empty, 0, { action: 'undo' }, expect.any(AbortSignal), { report: initial, route: 0 })
  expect(button(reject)).toBeTruthy()
})

test.each([true, false])('a changed revision or new solve resets consent on identical visits (pending: %s)', async pending => {
  const view = (revision: number, token: string) => {
    const data = report([1], revision)
    data.review!.token = token
    return <RecommendedRoute report={data} onEdit={vi.fn()} />
  }
  const { rerender } = render(view(0, 'first'))
  for (const next of [view(2, 'first'), view(2, 'second')]) {
    let finish!: () => void
    vi.mocked(verifyPrivateReview).mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    fireEvent.click(button(useRoute))
    fireEvent.click(button(confirm))
    const signal = vi.mocked(verifyPrivateReview).mock.lastCall![1]
    if (!pending) {
      finish()
      expect(await screen.findByText('Route confirmed')).toBeTruthy()
    }
    rerender(next)
    if (pending) {
      expect(signal.aborted).toBe(true)
      await act(async () => finish())
    }
    expect(button(useRoute).disabled).toBe(false)
    expect(screen.queryByText('Route confirmed')).toBeNull()
  }
})
