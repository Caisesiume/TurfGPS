import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import RecommendedRoute from './RecommendedRoute'
import { parse } from './StopReview'
import useStopEditor from './useStopEditor'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function Review({ road = '9223372036854775807' }: { road?: string }) {
  const shape = [11, 11.01, 11.02, 11.03, 11.04, 11.05, 11.06].map(longitude => ({ latitude: 57, longitude }))
  const zones = ['Pier', 'Oak'].map((name, i) => ({
    facts: i === 0 ? { takeoverPoints: 88, pointsPerHour: 1, typeId: 8 } : undefined,
    id: 810 - i, name, ...shape[i + 1]!, stop: shape[i + 1]!,
  }))
  const way = { kind: 'way' as const, osm_type: 'w', osm_id: road, from: 0, to: 3 }
  const map = {
    legs: [{ shape }, { shape: [shape[6]!, { latitude: 57, longitude: 11.07 }] }],
    zones,
    private_access: {
      warnings: [{ leg: 0, marked: [way,
        { kind: 'barrier' as const, osm_type: 'n', osm_id: '31', from: 3, to: 4, at: shape[4]! },
        { ...way, osm_id: '22', from: 4, to: 6 }] }],
      visits: zones.map(({ id }, i) => ({ zone: id, leg: 0, vertex: i + 1, mark: 0 })),
    },
  }
  const report = {
    routes: [[{ zone: 810, notices: ['Check signs.', 'Stopping unverified.'] }, { zone: 809, notices: ['Check access.'] }]],
    candidateLimitNotice: 'Only some candidates were checked.',
    routeInfo: [{ map, stretch: false, zoneDataStale: true, additionalTimeSeconds: '120' }],
  }
  const parsed = parse(JSON.stringify(report), 'service', undefined, true)
  const editor = useStopEditor({ input: { origin: shape[0]!, destination: shape[6]! }, minutes: '10' }, parsed)
  return <RecommendedRoute report={parsed} onEdit={vi.fn()} editor={editor} />
}

test('marked recommendations retain each verified notice through confirmation and reset on reassociation', () => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  const { rerender } = render(<Review />)
  function checkReview() {
    expect(screen.getByLabelText('Private stretch 1')).toBeTruthy()
    expect(screen.getByLabelText('Private gate 2')).toBeTruthy()
    const panel = screen.getByRole('region', { name: 'Stops and route details' })
    expect(panel.contains(screen.getByRole('region', { name: 'Route details' }))).toBe(true)
    expect(panel.contains(screen.getByRole('alert'))).toBe(false)
    const rows = within(panel).getAllByRole('listitem')
    expect(rows.map(row => [...row.children].map(p => p.textContent))).toEqual([
      ['Stop 1 · Pier Requires private road', 'Check signs.', 'Stopping unverified.'],
      ['Stop 2 · Oak Requires private road', 'Check access.'],
    ])
    expect(screen.getAllByText('Requires private road')).toHaveLength(2)
    expect(screen.getByText(/This route includes private property/)).toBeTruthy()
    expect(screen.getByText(/Manoeuvre times are estimates/)).toBeTruthy()
    expect(screen.getByText(/Zone data is stale/)).toBeTruthy()
    expect(screen.getByText('Only some candidates were checked.')).toBeTruthy()
    expect(screen.getByText(/\+2 min/)).toBeTruthy()
    expect(screen.queryByRole('button', { name: /Place stop|Choose a route|Suggest another/ })).toBeNull()
  }
  checkReview()
  expect(screen.queryByText('Use this route')).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Review zones' }))
  for (const name of ['Zone 1, Pier', 'Zone 2, Oak']) {
    const live = screen.getByText(/Zone [12] of 2/).closest('[aria-live="polite"]')!
    expect(live.textContent?.includes('88 pts · 1 pts/h · Bridge')).toBe(name.includes('Pier'))
    expect(screen.getByText(/This route includes private property/)).toBeTruthy()
    expect(screen.getByRole('button', { name }).getAttribute('aria-pressed')).toBe('true')
    expect(screen.queryByRole('button', { name: /Use this route|I confirm taking|Suggest another/ })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Keep zone' }))
  }
  fireEvent.click(screen.getByRole('button', { name: 'Use this route' }))
  fireEvent.click(screen.getByRole('button', { name: /I confirm taking/ }))
  expect(screen.getByText('Route confirmed')).toBeTruthy()
  checkReview()
  expect(screen.queryByRole('button', { name: /Review zones|Keep zone|Use this route/ })).toBeNull()
  rerender(<Review road="23" />)
  expect(screen.queryByText('Route confirmed')).toBeNull()
  expect(screen.queryByText('Use this route')).toBeNull()
  screen.getByRole('button', { name: 'Review zones' })
})

test('read-only kept pins reveal only the current facts and never enable rejection', () => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  render(<Review />)
  const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }))
  click('Review zones')
  click('Keep zone')
  click('Keep zone')
  click('Zone 1, Pier')
  const panel = screen.getByRole('region', { name: 'Stops and route details' })
  const pier = within(panel).getByRole('listitem', { current: true })
  expect(pier.textContent).toContain('88 pts · 1 pts/h · Bridge')
  expect(within(pier).getAllByText('Requires private road')).toHaveLength(1)
  panel.scrollTop = 180
  pier.getBoundingClientRect = () => new DOMRect(0, 40 - panel.scrollTop, 320, 240)
  click('Zone 1, Pier')
  expect(panel.scrollTop).toBe(40)
  click('Zone 2, Oak')
  expect(screen.getByText(/Zone 2 of 2 · Oak · Kept/).getAttribute('aria-live')).toBe('polite')
  expect(panel.textContent).not.toContain('88 pts')
  expect(screen.queryByRole('button', { name: /Suggest another|Keep zone|Review zones/ })).toBeNull()
  screen.getByRole('button', { name: 'Use this route' })
  click('Use this route')
  panel.scrollTop = 90
  click('I confirm taking this route across private property')
  screen.getByText('Route confirmed')
  expect(panel.scrollTop).toBe(0)
})

test('a kept pin resumes at the outstanding zone and an identical read-only replan clears partial choices', () => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  const { rerender } = render(<Review />)
  const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }))
  click('Zone 1, Pier')
  click('Keep zone')
  click('Zone 1, Pier')
  expect(screen.queryByRole('button', { name: /Keep zone|Use this route|Suggest another/ })).toBeNull()
  click('Review zones')
  screen.getByRole('button', { name: 'Zone 2, Oak', pressed: true })
  rerender(<Review />)
  click('Review zones')
  screen.getByRole('button', { name: 'Zone 1, Pier', pressed: true })
  click('Keep zone')
  expect(screen.queryByText('Use this route')).toBeNull()
  screen.getByRole('button', { name: 'Zone 2, Oak', pressed: true })
})

test('selecting a private route pin reveals its stop even on reselection', () => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  render(<Review />)
  const rows = screen.getAllByRole('listitem')
  const reveal = vi.fn()
  rows[0]!.scrollIntoView = reveal
  const pin = screen.getByRole('button', { name: 'Zone 1, Pier' })
  fireEvent.click(pin)
  expect(rows[0]!.getAttribute('aria-current')).toBe('true')
  fireEvent.click(pin)
  expect(reveal).toHaveBeenCalledTimes(2)
  fireEvent.click(screen.getByRole('button', { name: 'Zone 2, Oak' }))
  expect(rows[0]!.getAttribute('aria-current')).not.toBe('true')
  expect(rows[1]!.getAttribute('aria-current')).toBe('true')
})

test('group pins select one warned row and later pins select the unaffected visit', () => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  function mixed(vertex: number) {
    const [a, b, c, d] = [11, 11.01, 11.02, 11.03].map(longitude => ({ latitude: 57, longitude }))
    const zones = ['Pier', 'Oak', 'Lake'].map((name, i) => ({ id: i + 1, name, ...[a, b, d][i], stop: b }))
    const routes = [[{ zone: 1, additionalZones: [2], notices: ['Check signs.'] }, { zone: 3, notices: [] }]]
    const map = {
      legs: [{ shape: [a, b, c] }, { shape: [c, b, d, b, c] }], zones,
      private_access: {
        warnings: [{ leg: 0, marked: [{ kind: 'way', osm_type: 'w', osm_id: '13', from: 0, to: 2 }] }],
        visits: [{ zone: 1, additionalZones: [2], leg: 0, vertex: 1, mark: 0 }, { zone: 3, leg: 1, vertex, mark: null }],
      },
    }
    const routeInfo = [{ map, stretch: false, zoneDataStale: false, additionalTimeSeconds: '12' }]
    const report = parse(JSON.stringify({ routes, routeInfo, candidateLimitNotice: '' }), 'service', undefined, true)
    return <RecommendedRoute report={report} onEdit={vi.fn()} />
  }
  const { rerender } = render(mixed(1))
  const rows = screen.getAllByRole('listitem')
  expect(rows).toHaveLength(2)
  expect(rows[0]!.textContent).toContain('Pier, Oak Requires private road')
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  const reveal = vi.fn()
  rows[0]!.scrollIntoView = reveal
  fireEvent.click(screen.getByRole('button', { name: 'Zone 2, Oak' }))
  expect(reveal).toHaveBeenCalledOnce()
  expect(rows[0]!.getAttribute('aria-current')).toBe('true')
  for (const name of ['Zone 2, Oak', 'Zone 3, Lake', 'Zone 1, Pier']) {
    expect(screen.getByRole('button', { name }).getAttribute('aria-pressed')).toBe('true')
    expect(screen.queryByText('Use this route')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Keep zone' }))
  }
  fireEvent.click(screen.getByRole('button', { name: 'Use this route' }))
  fireEvent.click(screen.getByRole('button', { name: 'Zone 3, Lake' }))
  expect(rows[1]!.getAttribute('aria-current')).toBe('true')
  fireEvent.click(screen.getByRole('button', { name: /I confirm taking/ }))
  expect(screen.getByText('Route confirmed')).toBeTruthy()
  expect(screen.getAllByText('Requires private road')).toHaveLength(1)
  rerender(mixed(3))
  expect(screen.queryByText('Route confirmed')).toBeNull()
})
