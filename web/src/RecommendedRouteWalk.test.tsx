import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import RecommendedRoute from './RecommendedRoute'
import { parse } from './StopReview'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

test.each([
  [undefined, null], [0.4, '<1 m each way'], [42.6, '43 m each way'], [999.8, '1 km each way'],
] as const)('shows checked metres (%s) and clears walking instructions at a direct stop', (metres, label) => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  const car = { latitude: 57, longitude: 11 }
  const pier = { ...car, longitude: 11.001 }
  const hill = { ...car, latitude: 57.002 }
  const park = { ...hill, longitude: 11.001 }
  const end = { ...car, longitude: 11.01 }
  const notice = 'Check signs here.'
  const report = parse(JSON.stringify({
    candidateLimitNotice: '',
    routes: [[{ zone: 5, notices: [] }, { zone: 9, additionalZones: [3], notices: [notice] }, { zone: 8, notices: [] }]],
    routeInfo: [{ stretch: false, zoneDataStale: false, map: {
      legs: [{ shape: [car, end] }],
      zones: [
        { id: 5, name: 'Pier', ...pier, stop: car, walk: {
          outbound_metres: metres, return_metres: metres, outbound: [car, pier], return: [pier, car] } },
        { id: 9, facts: { takeoverPoints: 12, pointsPerHour: 3, typeId: 32767 },
          name: 'Hill', ...hill, stop: car, walk: { outbound_metres: 225, return_metres: 225, outbound: [car, hill], return: [hill, car] } },
        { id: 3, facts: { takeoverPoints: 25, pointsPerHour: 0, additionalTimeSeconds: '120' },
          name: 'Park', ...park, stop: car, walk: { outbound_metres: 1250, return_metres: 1250, outbound: [car, hill, park], return: [park, hill, car] } },
        { id: 8, name: 'Oak', ...end, stop: end },
      ],
    } }],
  }), 'service')
  render(<RecommendedRoute report={report} onEdit={vi.fn()} />)
  const details = within(screen.getByLabelText('Route details'))
  const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }))
  expect(details.queryByText(/return to the car/i)).toBeNull()
  click('Zone 1, Pier')
  expect(details.getByText('Walk toward zone 1, then return to the car.')).toBeTruthy()
  expect(details.queryByText(/each way/)?.textContent ?? null).toBe(label)
  for (const name of ['Hill', 'Park']) {
    click('Next zone')
    const live = details.getByRole('heading', { name }).closest('[aria-live]')!
    expect(live.textContent).toContain(name === 'Hill' ? '12 pts · 3 pts/h · Type 32767' : '25 pts · 0 pts/h · +2 min')
    if (name === 'Hill') expect(live.textContent).not.toMatch(/min|unavailable/)
    expect(details.getByText('Walk toward zones 2–3 in order, then return to the car.')).toBeTruthy()
    expect(details.getByText('1.25 km each way')).toBeTruthy()
    expect(details.getByText(notice)).toBeTruthy()
  }
  click('Next zone')
  expect(details.getByRole('heading', { name: 'Oak' })).toBeTruthy()
  expect(details.queryByText(/walk|return to the car|each way/i)).toBeNull()
})
