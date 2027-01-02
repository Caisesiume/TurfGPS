import { act, cleanup, fireEvent, render, renderHook, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import RecommendedRoute from './RecommendedRoute'
import useZoneReview from './useZoneReview'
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

function expectOutstanding() {
  expect(screen.queryByRole('button', { name: useRoute })).toBeNull()
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  expect(screen.queryByText('Route confirmed')).toBeNull()
}

function expectReviewBlocked() {
  expectOutstanding()
  for (const action of screen.queryAllByRole<HTMLButtonElement>('button', { name: /Review zones|Keep zone/ })) {
    expect(action.disabled).toBe(true)
  }
}

function openConfirmation(count: number) {
  expectOutstanding()
  const launch = screen.queryByRole('button', { name: 'Review zones' })
  if (launch) fireEvent.click(launch)
  const seen = new Set<string>()
  for (let i = 0; i < count; i++) {
    expectOutstanding()
    const pin = screen.getByRole('button', { name: /^Zone \d+,/, pressed: true })
    seen.add(pin.getAttribute('aria-label') ?? pin.textContent)
    expect(seen.size).toBe(i + 1)
    fireEvent.click(button(/^Keep zone$/))
  }
  fireEvent.click(button(useRoute))
}

test('focused actions and one persistent announcement follow Keep across visits', () => {
  const data = groupedReport()
  const zones = data.routeInfo![0]!.map!.zones
  zones[0]!.facts = { takeoverPoints: 0, pointsPerHour: 1 }
  zones[1]!.facts = { takeoverPoints: 10, pointsPerHour: 2, additionalTimeSeconds: '30' }
  render(<RecommendedRoute report={data} onEdit={vi.fn()} />)
  fireEvent.click(button(/^Review zones$/))
  const keep = button(/^Keep zone$/)
  keep.focus()
  const live = screen.getByText(/Zone 1 of 3 · Pier/).closest('[aria-live="polite"]')!
  expect(live.textContent).toContain('0 pts · 1 pts/h')
  const details = screen.getByRole('region', { name: 'Stops and route details' })
  const warning = screen.getByRole('alert')
  expect(details.contains(live)).toBe(true)
  expect(details.nextElementSibling).toBe(warning)
  expect(warning.nextElementSibling).toBe(keep.parentElement)
  for (const name of ['Oak', 'Lake']) {
    details.scrollTop = 100
    live.scrollTop = 60
    fireEvent.click(keep)
    expect(document.activeElement).toBe(keep)
    expect(details.scrollTop).toBe(0)
    expect(live.scrollTop).toBe(0)
    expect(live.textContent).toContain(name)
    if (name === 'Oak') expect(live.textContent).toContain('10 pts · 2 pts/h · +30 s')
    else expect(live.textContent).not.toContain('pts')
    expect(screen.getAllByRole('button', { name: /Suggest another/ })).toHaveLength(1)
    expect(button(new RegExp('Suggest another.*' + name)).parentElement).toBe(keep.parentElement)
  }
})

test('rotation keeps private review and confirmation keyboard focus in view', () => {
  render(<RecommendedRoute report={report([1])} onEdit={vi.fn()} />)
  const route = screen.getByRole('region', { name: 'Route with zones' })
  route.getBoundingClientRect = () => new DOMRect(0, 0, 568, 320)
  fireEvent.click(button(/^Review zones$/))
  const keep = /^Keep zone$/
  for (const name of [keep, useRoute, /^Back to review$/, confirm]) {
    const action = button(name)
    action.focus()
    const matches = vi.spyOn(action, 'matches').mockReturnValue(true)
    route.scrollTop = 0
    action.getBoundingClientRect = () => new DOMRect(290, 302 - route.scrollTop, 120, 68)
    fireEvent.resize(window)
    expect(document.activeElement).toBe(action)
    expect(action.getBoundingClientRect().bottom).toBeLessThanOrEqual(316)
    matches.mockRestore()
    if (name === keep || name === useRoute) fireEvent.click(action)
  }
  expect(verifyPrivateReview).not.toHaveBeenCalled()
})

test('pointer focus leaves private actions in place until the click lands', () => {
  render(<RecommendedRoute report={report([1])} onEdit={vi.fn()} />)
  fireEvent.click(button(/^Review zones$/))
  const row = screen.getByRole('listitem')
  const details = screen.getByRole('region', { name: 'Stops and route details' })
  const warning = screen.getByRole('alert')
  const revealWarning = vi.fn()
  warning.scrollIntoView = revealWarning
  const scroll = vi.fn()
  row.scrollIntoView = details.scrollIntoView = scroll
  function pointerFocus(target: HTMLButtonElement) {
    const matches = vi.spyOn(target, 'matches').mockReturnValue(false)
    target.focus()
    matches.mockRestore()
    expect(scroll).not.toHaveBeenCalled()
  }
  pointerFocus(button(reject))
  pointerFocus(button(/^Keep zone$/))
  fireEvent.click(button(/^Keep zone$/))
  pointerFocus(button(useRoute))
  expect(revealWarning).not.toHaveBeenCalled()
  fireEvent.click(button(useRoute))
  expect(document.activeElement).toBe(button(/^Back to review$/))
  expect(screen.getByRole('group', { name: 'Confirm route' }).getAttribute('aria-describedby')).toBe(warning.id)
  pointerFocus(button(confirm))
  expect(revealWarning).toHaveBeenCalledOnce()
  expect(verifyPrivateReview).not.toHaveBeenCalled()
  fireEvent.click(button(/^Back to review$/))
  expect(document.activeElement).toBe(button(useRoute))
  expect(verifyPrivateReview).not.toHaveBeenCalled()
})

test('focused rejection targets the second member and preserves it on retry', async () => {
  const initial = groupedReport()
  vi.mocked(editReview).mockRejectedValueOnce(new Error('Try again.'))
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  fireEvent.click(button(/^Zone 2, Oak/))
  const suggest = button(/Suggest another.*Oak at stop 1 \(2 of 2\)/)
  fireEvent.click(suggest)
  expect(editReview).toHaveBeenCalledWith(initial, 0, { action: 'reject', zone: 2, requestReserve: true }, expect.any(AbortSignal))
  expect(suggest.disabled).toBe(true)
  expect(button(/^Keep zone$/).disabled).toBe(true)
  await screen.findByText('Try again.')
  expect(button(/Suggest another.*Oak/).disabled).toBe(false)
  expect(button(/^Keep zone$/).disabled).toBe(false)
})

test('a later replacement and Undo reveal the selected visit with its update', async () => {
  const initial = report([1, 2])
  const replacement = report([1, 3], 1, 2, 3)
  const restored = report([1, 2], 2)
  replacement.routeInfo![0]!.map!.zones[1]!.facts = { takeoverPoints: 35, pointsPerHour: 2 }
  restored.routeInfo![0]!.map!.zones[1]!.facts = { takeoverPoints: 77, pointsPerHour: 0 }
  vi.mocked(editReview).mockResolvedValueOnce(replacement).mockResolvedValueOnce(restored)
  const original = HTMLElement.prototype.scrollIntoView
  const reveal = vi.fn()
  HTMLElement.prototype.scrollIntoView = reveal
  try {
    render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
    fireEvent.click(button(/Suggest another.*Oak/))
    for (const message of [/Suggested replacement.*Lake/, /Zone restored/]) {
      const update = await screen.findByText(message)
      const row = screen.getAllByRole('listitem')[1]!
      expect(reveal.mock.contexts).toContain(row)
      expect(row.contains(update)).toBe(true)
      const lake = row.textContent?.includes('Lake')
      expect(screen.getByText(/Zone 2 of 2/).textContent).toContain(lake ? '35 pts · 2 pts/h' : '77 pts · 0 pts/h')
      expect(screen.getAllByText('Requires private road')).toHaveLength(lake ? 1 : 2)
      expectOutstanding()
      if (row.textContent?.includes('Lake')) fireEvent.click(within(row).getByRole('button', { name: 'Undo' }))
    }
  } finally {
    HTMLElement.prototype.scrollIntoView = original
  }
})

test('confirmation and Back restore the private warning and estimate on focus', () => {
  render(<RecommendedRoute report={groupedReport()} onEdit={vi.fn()} />)
  openConfirmation(3)
  const panel = screen.getByRole('region', { name: 'Stops and route details' })
  panel.scrollTop = 100
  button(confirm).focus()
  expect(panel.scrollTop).toBe(0)
  panel.scrollTop = 100
  fireEvent.click(button(/^Back to review$/))
  expect(document.activeElement).toBe(button(useRoute))
  expect(panel.scrollTop).toBe(0)
})

test('skipping a shared member by pin wraps to it before explicit private confirmation', async () => {
  const initial = groupedReport()
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  expectOutstanding()
  fireEvent.click(button(/^Review zones$/))
  expect(button(/^Zone 1, Pier/).getAttribute('aria-pressed')).toBe('true')
  fireEvent.click(button(/^Zone 2, Oak/))
  for (const pin of [/^Zone 2, Oak/, /^Zone 3, Lake/, /^Zone 1, Pier/]) {
    expectOutstanding()
    expect(button(pin).getAttribute('aria-pressed')).toBe('true')
    expect(screen.getAllByRole('listitem')).toHaveLength(2)
    expect(screen.getAllByText('Requires private road')).toHaveLength(1)
    expect(screen.getByText(/This route includes private property/)).toBeTruthy()
    fireEvent.click(button(/^Keep zone$/))
  }
  expect(editReview).not.toHaveBeenCalled()
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  const details = screen.getByRole('region', { name: 'Stops and route details' })
  expect(details.firstElementChild?.textContent).toContain('Extra time')
  fireEvent.click(button(useRoute))
  expect(screen.queryByText('Route confirmed')).toBeNull()
  expect(verifyPrivateReview).not.toHaveBeenCalled()
  fireEvent.click(button(confirm))
  expect(verifyPrivateReview).toHaveBeenCalledWith(initial, expect.any(AbortSignal))
  await screen.findByText('Route confirmed')
  expect(screen.queryAllByRole('button', { name: /Review zones|Keep zone|Suggest another|Undo/ })).toHaveLength(0)
})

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
  openConfirmation(3)
  fireEvent.click(button(members[removed - 1]!))
  expect(editReview).toHaveBeenCalledWith(initial, 0, { action: 'reject', zone: removed, requestReserve: true }, expect.any(AbortSignal))
  for (const name of [...actions, confirm, /Back to review/]) expect(button(name).disabled).toBe(true)
  expect(await screen.findByText(/No replacement fits/)).toBeTruthy()
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  expect(button(removed === 1 ? /Suggest another.*Oak/ : reject).disabled).toBe(false)
  openConfirmation(2)
  fireEvent.click(button(/Undo/))
  expect(button(confirm).disabled).toBe(true)
  expect(await screen.findByText('Zone restored.')).toBeTruthy()
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  expect(screen.getAllByRole('button', { name: /Suggest another/ })).toEqual([button(members[removed - 1]!)])
  fireEvent.click(button(/^All zones$/))
  for (const name of actions) expect(button(name).disabled).toBe(false)
  vi.mocked(verifyPrivateReview).mockResolvedValueOnce(undefined)
  openConfirmation(3)
  fireEvent.click(button(confirm))
  expect(verifyPrivateReview).toHaveBeenCalledWith(restored, expect.any(AbortSignal))
  for (const name of actions) expect(button(name).disabled).toBe(true)
  expect(await screen.findByText('Route confirmed')).toBeTruthy()
  expect(screen.queryByRole('button', { name: /Suggest another|Undo/ })).toBeNull()
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  expect(screen.getByText('Pier, Oak')).toBeTruthy()
})

test('identical long names stay distinct and a read-only route has no rejection actions', async () => {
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
  openConfirmation(3)
  expect(editReview).not.toHaveBeenCalled()
  expect(verifyPrivateReview).not.toHaveBeenCalled()
  fireEvent.click(button(confirm))
  expect(verifyPrivateReview).toHaveBeenCalledWith(locked, expect.any(AbortSignal))
  await screen.findByText('Route confirmed')
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
})

test('an untouched private review that expires at final confirmation requires replanning', async () => {
  const initial = report([1])
  vi.mocked(verifyPrivateReview).mockRejectedValueOnce(new ReviewUnavailableError('This review has expired. Replan your journey.'))
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  openConfirmation(1)
  expect(verifyPrivateReview).not.toHaveBeenCalled()
  fireEvent.click(button(confirm))
  expect(verifyPrivateReview).toHaveBeenCalledWith(initial, expect.any(AbortSignal))
  expect(await screen.findByText(/review has expired/)).toBeTruthy()
  expect(screen.queryByText('Route confirmed')).toBeNull()
  expect(screen.queryByRole('button', { name: /I confirm taking|Use this route|Review zones|Keep zone|Suggest another/ })).toBeNull()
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
  if (open) openConfirmation(2)
  fireEvent.click(button(/Suggest another.*VisitPark/))
  expect(await screen.findByText(message)).toBeTruthy()
  const stale = screen.queryByRole('button', { name: confirm })
  if (stale) fireEvent.click(stale)
  expect(screen.queryByText('Route confirmed')).toBeNull()
  expect(screen.getByText(/This route can no longer be confirmed/)).toBeTruthy()
  expect(screen.queryAllByRole('button', { name: /Use this route|I confirm taking|Back to review|Review zones|Keep zone|Suggest another|Undo/ })).toHaveLength(0)
  expect(screen.getByRole('list', { name: 'Route stops' }).textContent).toContain('VisitPark')
  expect(screen.getByText(/This route includes private property/)).toBeTruthy()
  expect(button(/Back to edit/).disabled).toBe(false)
})

test('a mixed private route locks consent while checking and resets the prompt on replacement', async () => {
  const initial = report([1, 3])
  let finish!: (value: Report) => void
  vi.mocked(editReview).mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  openConfirmation(2)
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
  openConfirmation(2)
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
  expectReviewBlocked()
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
    openConfirmation(1)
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
    expectOutstanding()
    expect(button(/^Review zones$/).disabled).toBe(false)
  }
})

function reserveReview(zone: number) {
  const other = zone === 2 ? 3 : 2
  const initial = report([1, other])
  const offered = report([other], 1, 1)
  const accepted = report([2, 3], 2)
  const info = accepted.routeInfo![0]!
  const index = zone - 2
  const bound = { coordinateBorderline: true, stoppingUnverified: true, upperBoundSeconds: '75' } as const
  const proposal = { ...bound, zone: info.map!.zones[index]!, privateVisit: info.map!.private_access!.visits[index]!, requiresWalk: false }
  offered.review!.reserve = proposal
  accepted.review!.canUndo = true
  accepted.routes[0]![index]!.reserve = bound
  accepted.routes[0]![index]!.notices = ['We’re unsure whether you can stop here.']
  delete info.additionalTimeSeconds
  info.additionalTimeRangeSeconds = { lower: '0', upper: '75' }
  return { initial, offered, accepted, index, proposal }
}

test.each([2, 3])('private reserve %i keeps the exact road notice through confirmation', async zone => {
  const { initial, offered, accepted, index, proposal } = reserveReview(zone)
  vi.mocked(editReview).mockResolvedValueOnce(offered).mockResolvedValueOnce(accepted)
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  openConfirmation(2)
  fireEvent.click(button(reject))
  const offer = await screen.findByRole('group', { name: 'Optional reserve ' + proposal.zone.name })
  expect(within(offer).queryAllByText('Requires private road')).toHaveLength(zone === 2 ? 1 : 0)
  expect(offer.textContent).toContain('Uncertain coordinates')
  expect(offer.textContent).toContain('unsure whether you can stop')
  expect(offer.textContent).toContain('+1 min 15 s')
  expectReviewBlocked()
  expect(screen.getByLabelText('Private stretch 1')).toBeTruthy()
  fireEvent.click(button(/Accept reserve/))
  expect(editReview).toHaveBeenLastCalledWith(offered, 0, { action: 'accept', zone }, expect.any(AbortSignal))
  await screen.findByText('Reserve accepted.')
  function checkStops() {
    const rows = screen.getAllByRole('listitem')
    expect(rows[index]!.textContent).toContain('Reserve')
    expect(rows[index]!.textContent).toContain('Uncertain coordinates')
    expect(rows[index]!.textContent).toContain('unsure whether you can stop')
    expect(rows[0]!.textContent).toContain('Requires private road')
    expect(rows[1]!.textContent).not.toContain('Requires private road')
    expect(screen.getByText('0 min to +1 min 15 s')).toBeTruthy()
    expect(screen.getByLabelText('Private stretch 1')).toBeTruthy()
  }
  checkStops()
  openConfirmation(2)
  fireEvent.click(button(confirm))
  expect(verifyPrivateReview).toHaveBeenCalledWith(accepted, expect.any(AbortSignal))
  await screen.findByText('Route confirmed')
  checkStops()
})

test('skipping a private reserve unlocks confirmation on the original checked revision', async () => {
  const { initial, offered } = reserveReview(2)
  vi.mocked(editReview).mockResolvedValueOnce(offered)
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  fireEvent.click(button(reject))
  fireEvent.click(await screen.findByRole('button', { name: 'Skip' }))
  expect(screen.queryByText('Requires private road')).toBeNull()
  expect(screen.getByText(/Reserve skipped/)).toBeTruthy()
  openConfirmation(1)
  fireEvent.click(button(confirm))
  expect(vi.mocked(verifyPrivateReview).mock.lastCall?.[0]).toBe(offered)
  await screen.findByText('Route confirmed')
})

test('Undo after acceptance clears the range, notice and confirmation prompt', async () => {
  const { initial, offered, accepted } = reserveReview(2)
  const restored = report([3], 3)
  vi.mocked(editReview).mockResolvedValueOnce(offered).mockResolvedValueOnce(accepted).mockResolvedValueOnce(restored)
  render(<RecommendedRoute report={initial} onEdit={vi.fn()} />)
  fireEvent.click(button(reject))
  fireEvent.click(await screen.findByRole('button', { name: /Accept reserve/ }))
  await screen.findByText('Reserve accepted.')
  openConfirmation(2)
  fireEvent.click(button(/Undo/))
  expect(button(confirm).disabled).toBe(true)
  expect(editReview).toHaveBeenLastCalledWith(accepted, 0, { action: 'undo' }, expect.any(AbortSignal), { report: offered, route: 0 })
  await screen.findByText('Reserve removed.')
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  expect(screen.queryByText(/Requires private road|Uncertain coordinates|0 min to/)).toBeNull()
  expect(screen.getByLabelText('Private stretch 1')).toBeTruthy()
  expectOutstanding()
  expect(button(/^Review zones$/).disabled).toBe(false)
})

test('a declined offer cannot be accepted and Undo uses the checked report', async () => {
  const { initial, offered } = reserveReview(2)
  const restored = report([1, 3], 2)
  vi.mocked(editReview).mockResolvedValueOnce(offered).mockResolvedValueOnce(restored)
  const { result } = renderHook(() => useZoneReview(initial))
  await act(() => result.current.edit({ action: 'reject', zone: 1, requestReserve: true }))
  act(() => result.current.dismissReserve())
  expect(result.current.proposal).toBeUndefined()
  await act(() => result.current.edit({ action: 'accept', zone: 2 }))
  expect(editReview).toHaveBeenCalledTimes(1)
  await act(() => result.current.edit({ action: 'undo' }))
  expect(vi.mocked(editReview).mock.lastCall?.[0]).toBe(offered)
  expect(result.current.report).toBe(restored)
})
