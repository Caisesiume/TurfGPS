import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import RecommendedRoute from './RecommendedRoute'
import { parse } from './StopReview'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const start = { latitude: 57, longitude: 11 }
const quay = { ...start, longitude: 11.01 }
const park = { ...start, longitude: 11.02 }
const hill = { latitude: 57.01, longitude: 11.015 }
const end = { ...start, longitude: 11.03 }
const shared = 'Stopping legality at the quay is unverified.'
const second = 'Check signs at the park.'
const alternative = 'Check parking at the hill.'

function review(sharedNotices = [shared]) {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  const report = parse(JSON.stringify({
    candidateLimitNotice: '',
    routes: [
      [{ zone: 810, additionalZones: [102], notices: sharedNotices }, { zone: 526, notices: [second] }],
      [{ zone: 439, notices: [alternative] }],
    ],
    routeInfo: [
      {
        stretch: false, zoneDataStale: true, additionalTimeSeconds: '120',
        map: {
          legs: [{ shape: [start, quay] }, { shape: [quay, park] }, { shape: [park, end] }],
          zones: [
            { id: 810, name: 'Pier', ...quay, stop: quay },
            { id: 102, name: 'Beacon', ...quay, latitude: 57.0005, stop: quay },
            { id: 526, name: 'Oak', ...park, stop: park },
          ],
        },
      },
      {
        stretch: true, gain: [439], zoneDataStale: false, additionalTimeSeconds: '300',
        map: {
          // The checked legs snap to opposite sides of the stop. Summit is north of it.
          legs: [
            { shape: [start, { ...hill, longitude: 11.014 }] },
            { shape: [{ ...hill, longitude: 11.016 }, end] },
          ],
          zones: [{ id: 439, name: 'Summit', ...hill, latitude: 57.014, stop: hill }],
        },
      },
    ],
  }), 'service')
  const edit = vi.fn()
  render(<RecommendedRoute report={report} onEdit={edit} />)
  return edit
}

function click(name: string) {
  fireEvent.click(screen.getByRole('button', { name }))
}

function choose(value: string) {
  fireEvent.change(screen.getByRole('combobox', { name: 'Choose a route' }), { target: { value } })
}

function expectMap(names: string[], legs: number) {
  expect(screen.getAllByRole('img', { name: /Driving route/ })).toHaveLength(1)
  expect(screen.getAllByLabelText(/^Leg \d+$/)).toHaveLength(legs)
  const pins = screen.getAllByRole('button', { name: /^Zone / })
  expect(pins.map(pin => pin.getAttribute('aria-label'))).toEqual(names.map((name, i) => `Zone ${i + 1}, ${name}`))
  expect(pins.map(pin => pin.textContent)).toEqual(names.map((_, i) => String(i + 1)))
  expect(screen.queryByLabelText(/corridor/i)).toBeNull()
  expect(screen.queryByText(/corridor/i)).toBeNull()
}

function expectSelection(name: string, notice: string) {
  expect(screen.getByText('Stop')).toBeTruthy()
  expect(screen.getByRole('heading', { name })).toBeTruthy()
  expect(screen.getByRole('button', { pressed: true }).getAttribute('aria-label')).toContain(', ' + name)
  for (const text of [shared, second, alternative]) {
    expect(screen.queryByText(text) !== null).toBe(text === notice)
  }
}

test('numbers zones in visit order and keeps the same stop notice across a shared walk', () => {
  review()
  expect(screen.getByText('3 zones')).toBeTruthy()
  expect(screen.getByText(/2 stops/)).toBeTruthy()
  expect(screen.getAllByText(shared)).toHaveLength(1)
  expect(screen.getByText(second)).toBeTruthy()
  click('Review zones')
  expectSelection('Pier', shared)
  expect(screen.getByText('Zone 1 of 3 · Stop 1 of 2')).toBeTruthy()
  click('Next zone')
  expectSelection('Beacon', shared)
  expect(screen.getByText('Zone 2 of 3 · Stop 1 of 2')).toBeTruthy()
  click('Next zone')
  expectSelection('Oak', second)
  expect(screen.getByText('Zone 3 of 3 · Stop 2 of 2')).toBeTruthy()
  click('Previous')
  expectSelection('Beacon', shared)
  click('Overview')
  expect(screen.getAllByText(shared)).toHaveLength(1)
  expect(screen.queryByRole('button', { pressed: true })).toBeNull()
  fireEvent.click(screen.getByText(second))
  expectSelection('Oak', second)
})

test('groups notices by visit and resets the details scroll on zone changes', () => {
  const unsure = 'We’re unsure whether you can stop here.'
  review([shared, unsure])
  const details = screen.getByRole('region', { name: 'Route details' })
  const row = within(details).getByRole('button', { name: /Stop 1 · Zones 1–2/ })
  expect(within(row).getByText(shared)).toBeTruthy()
  expect(screen.getAllByText(unsure)).toHaveLength(1)
  expect(within(details).getByRole('button', { name: /Stop 2 · Zone 3/ })).toBeTruthy()
  details.scrollTop = 100
  fireEvent.click(within(row).getByText(unsure))
  expectSelection('Pier', shared)
  expect(details.scrollTop).toBe(0)
  details.scrollTop = 80
  click('Zone 2, Beacon')
  expectSelection('Beacon', shared)
  expect(details.scrollTop).toBe(0)
})

test('switching replaces the route, pins and stale data warning and resets the selected stop', () => {
  const edit = review()
  expectMap(['Pier', 'Beacon', 'Oak'], 3)
  click('Zone 2, Beacon')
  expectSelection('Beacon', shared)
  expect(screen.getByText(/Zone data is stale/i)).toBeTruthy()
  choose('1')
  expectMap(['Summit'], 2)
  expect(screen.queryByText(/Zone data is stale/i)).toBeNull()
  expect(screen.queryByText(shared)).toBeNull()
  expect(screen.getByText(alternative)).toBeTruthy()
  expect(screen.getByText('1 zone')).toBeTruthy()
  click('Zone 1, Summit')
  expectSelection('Summit', alternative)
  choose('0')
  expectMap(['Pier', 'Beacon', 'Oak'], 3)
  expect(screen.getByText(/Zone data is stale/i)).toBeTruthy()
  expect(screen.queryByText(alternative)).toBeNull()
  expect(screen.getByText('3 zones')).toBeTruthy()
  expect(edit).not.toHaveBeenCalled()
  click('Back to edit')
  expect(edit).toHaveBeenCalledTimes(1)
})

test('an uncrowded overview shows the zone name on the map before selection', () => {
  review()
  choose('1')
  const map = screen.getByRole('img', { name: /Driving route/ }).parentElement!
  const label = within(map).getByText('Summit')
  expect(label.closest('title, desc, [hidden], .sr-only')).toBeNull()
  expect(getComputedStyle(label).display).not.toBe('none')
  expect(getComputedStyle(label).visibility).not.toBe('hidden')
  const pin = within(map).getByRole('button', { name: 'Zone 1, Summit' })
  const distance = Math.hypot(
    parseFloat(label.style.left) - parseFloat(pin.style.left),
    parseFloat(label.style.top) - parseFloat(pin.style.top),
  )
  expect(distance).toBeGreaterThan(22)
  expect(distance).toBeLessThan(80)
})

test('keeps the gap between checked legs and the stop south of its zone', () => {
  review()
  choose('1')
  const map = screen.getByRole('img', { name: /Driving route/ })
  const legs = within(map).getAllByLabelText(/^Leg \d+$/).map(leg => leg.getAttribute('points')!)
  expect(legs.map(leg => leg.split(' ').length)).toEqual([2, 2])
  // The road casing may repeat a checked shape, but must never bridge the gap.
  expect(new Set([...map.querySelectorAll('polyline')].map(line => line.getAttribute('points')))).toEqual(new Set(legs))
  const [left, y] = legs[0]!.split(' ')[1]!.split(',').map(Number) as [number, number]
  const [right, nextY] = legs[1]!.split(' ')[0]!.split(',').map(Number) as [number, number]
  expect(left).toBeLessThan(right)
  expect(y).toBeCloseTo(nextY)
  for (const line of map.querySelectorAll('line')) {
    const xs = ['x1', 'x2'].map(key => Number(line.getAttribute(key)))
    if (Number(line.getAttribute('y1')) === y && Number(line.getAttribute('y2')) === y) {
      expect(Math.min(...xs) > left || Math.max(...xs) < right).toBe(true)
    }
  }
  const pin = screen.getByRole('button', { name: 'Zone 1, Summit' })
  expect(parseFloat(pin.style.top)).toBeLessThan(y)
  // The actual stop is midway between the two snaps, not at either endpoint.
  const marks = [...map.querySelectorAll('circle')].map(circle =>
    [Number(circle.getAttribute('cx')), Number(circle.getAttribute('cy'))])
  expect(marks).toContainEqual([expect.closeTo((left + right) / 2), expect.closeTo(y)])
})

test('the stretch explanation does not present a database ID as a zone number', () => {
  review()
  choose('1')
  const details = screen.getByRole('region', { name: 'Route details' })
  expect(details.textContent).toMatch(/over time limit|exceeds your additional-time limit/i)
  expect(details.textContent).not.toContain('439')
})
