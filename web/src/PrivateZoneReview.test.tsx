import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import RecommendedRoute from './RecommendedRoute'
import type { parse } from './StopReview'
import { editReview } from './zoneReview'

type Report = ReturnType<typeof parse>

vi.mock('./zoneReview', async importOriginal => ({
  ...await importOriginal<typeof import('./zoneReview')>(), editReview: vi.fn(),
}))

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.mocked(editReview).mockReset()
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
  finish(report([2, 3], 1, 1, 2))
  expect(await screen.findByText(/Suggested.*Oak/)).toBeTruthy()
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  fireEvent.click(button(useRoute))
  fireEvent.click(button(confirm))
  expect(screen.getByText('Route confirmed')).toBeTruthy()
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
  fireEvent.click(button(/Undo/))
  expect(await screen.findByText('Zone restored.')).toBeTruthy()
  expect(editReview).toHaveBeenLastCalledWith(empty, 0, { action: 'undo' }, expect.any(AbortSignal), { report: initial, route: 0 })
  expect(button(reject)).toBeTruthy()
})

test('a changed revision or new solve resets consent even on identical visits', () => {
  const view = (revision: number, token: string) => {
    const data = report([1], revision)
    data.review!.token = token
    return <RecommendedRoute report={data} onEdit={vi.fn()} />
  }
  const { rerender } = render(view(0, 'first'))
  for (const next of [view(2, 'first'), view(2, 'second')]) {
    fireEvent.click(button(useRoute))
    fireEvent.click(button(confirm))
    rerender(next)
    expect(button(useRoute)).toBeTruthy()
  }
})
