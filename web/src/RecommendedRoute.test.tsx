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
const limit = 'Only some candidates were checked.'

function review(sharedNotices = [shared], summit = 'Summit', withWalk = false) {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  const summitPoint = { ...hill, latitude: 57.014 }
  const report = parse(JSON.stringify({
    candidateLimitNotice: limit,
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
            { id: 810, facts: { takeoverPoints: 0, pointsPerHour: 0, additionalTimeSeconds: '0' },
              name: 'Pier', ...quay, stop: quay },
            { id: 102, facts: { takeoverPoints: 185, pointsPerHour: 4, typeId: 23, additionalTimeSeconds: '61.000000001' },
              name: 'Beacon', ...quay, latitude: 57.0005, stop: quay },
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
          zones: [{ id: 439, name: summit, ...summitPoint, stop: hill,
            walk: withWalk ? { outbound: [hill, summitPoint], return: [summitPoint, hill] } : undefined }],
        },
      },
    ],
  }), 'service')
  const edit = vi.fn()
  const { rerender } = render(<RecommendedRoute report={report} onEdit={edit} />)
  return { edit, refresh: () => rerender(<RecommendedRoute report={{ ...report }} onEdit={edit} />) }
}

function click(name: string) {
  fireEvent.click(screen.getByRole('button', { name }))
}

function chooser() {
  return screen.getByRole('button', { name: 'Choose a route' })
}

function compare() {
  // Model native opening focus in jsdom, leaving focus return to the chooser.
  const dialog = screen.getByRole<HTMLDialogElement>('dialog', { hidden: true })
  dialog.showModal ??= () => {
    dialog.open = true
    dialog.querySelector('button')?.focus()
  }
  dialog.close ??= () => { dialog.open = false }
  fireEvent.click(chooser())
  return screen.getByRole<HTMLDialogElement>('dialog', { name: 'Compare routes' })
}

function choose(route: number) {
  const previous = chooser().textContent!.trim()
  const dialog = compare()
  const current = within(dialog).getByRole('button', { current: true })
  expect(current.textContent).toContain(previous)
  fireEvent.click(within(dialog).getByRole('button', { name: new RegExp(`^Route ${route}`) }))
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(document.activeElement).toBe(chooser())
  expect(chooser().textContent).toContain('Route ' + route)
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

test.each(['Overview', 'Back to route'])('returns keyboard focus to Review zones via %s', exit => {
  const { refresh } = review()
  const launch = () => screen.getByRole('button', { name: 'Review zones' })
  launch().focus()
  click('Review zones')
  expect.soft(document.activeElement === screen.getByRole('heading', { name: 'Pier' })).toBe(true)
  const next = screen.getByRole('button', { name: 'Next zone' })
  next.focus()
  refresh()
  expect(document.activeElement).toBe(next)
  if (exit === 'Back to route') {
    click('Next zone')
    click('Next zone')
  }
  screen.getByRole('button', { name: exit }).focus()
  click(exit)
  expect(document.activeElement === launch()).toBe(true)
  chooser().focus()
  refresh()
  expect(document.activeElement).toBe(chooser())
})

test('announces selected facts even when stale and clears them for missing metadata', () => {
  review()
  expect(screen.queryByText(/pts/)).toBeNull()
  click('Review zones')
  const live = screen.getByRole('heading', { name: 'Pier' }).closest('[aria-live="polite"]')!
  expect(live.textContent).toContain('0 pts · 0 pts/h · 0 min')
  expect(screen.getByText(/Zone data is stale/)).toBeTruthy()
  click('Next zone')
  expect(live.textContent).toContain('185 pts · 4 pts/h · Summit · +1 min 1.000000001 s')
  expect(screen.getByText('185 takeover points')).toBeTruthy()
  expect(screen.getByText('4 points per hour')).toBeTruthy()
  click('Next zone')
  expect(live.textContent).not.toMatch(/pts|Summit|min/)
})

test('tapping Review zones and Overview needs no prior button focus', () => {
  review()
  const tap = (name: string) => fireEvent.click(screen.getByRole('button', { name }), { detail: 1 })
  tap('Review zones')
  expect(document.activeElement).toBe(screen.getByRole('heading', { name: 'Pier' }))
  tap('Overview')
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Review zones' }))
})

test('a tap without prior button focus returns to the original notice after changing zones', () => {
  review()
  const notice = () => screen.getByRole('button', { name: /Stop 2 · Zone 3/ })
  fireEvent.click(within(notice()).getByText(second), { detail: 1 })
  expect.soft(document.activeElement === screen.getByRole('heading', { name: 'Oak' })).toBe(true)
  click('Previous')
  click('Overview')
  expect(document.activeElement === notice()).toBe(true)
})

test.each([
  ['Next zone', 'Oak'],
  ['Previous', 'Pier'],
] as const)('%s keeps focus in the review at the endpoint', (direction, zone) => {
  review()
  click('Review zones')
  click('Next zone')
  screen.getByRole('button', { name: direction }).focus()
  click(direction)
  expect(document.activeElement === screen.getByRole('heading', { name: zone })).toBe(true)
})

test.each([
  ['Back to route', 280, 500, 400],
  ['Overview', 150, 500, 458],
  ['Back to route', 150, 320, 316],
] as const)('restores notice scroll via %s at height %i and row offset %i', (exit, height, offset, expected) => {
  review()
  const panel = screen.getByRole('region', { name: 'Route details' })
  const notice = () => screen.getByRole('button', { name: /Stop 2 · Zone 3/ })
  panel.scrollTop = 400
  notice().focus()
  fireEvent.click(notice())
  expect(panel.scrollTop).toBe(0)

  // jsdom has no layout. Model row reflow and a 60px sticky footer after rotation.
  const bounds = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
    if (this === panel) return new DOMRect(0, 0, 360, height)
    if (this.hasAttribute('data-notice')) return new DOMRect(0, offset - panel.scrollTop, 360, 44)
    return new DOMRect(0, height - 60, 360, 60)
  })
  try {
    click(exit)
    expect(document.activeElement).toBe(notice())
    expect(panel.scrollTop).toBe(expected)
  } finally {
    bounds.mockRestore()
  }
})

test('selecting a map pin keeps focus on the map', () => {
  const { refresh } = review()
  const pin = screen.getByRole('button', { name: 'Zone 2, Beacon' })
  pin.focus()
  fireEvent.click(pin)
  refresh()
  expect(document.activeElement).toBe(pin)
  expectSelection('Beacon', shared)
})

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
  const parkRow = within(details).getByRole('button', { name: /Stop 2 · Zone 3/ })
  within(parkRow).getByText(second)
  details.scrollTop = 100
  fireEvent.click(within(row).getByText(unsure))
  expectSelection('Pier', shared)
  expect(details.scrollTop).toBe(0)
  details.scrollTop = 80
  click('Zone 2, Beacon')
  expectSelection('Beacon', shared)
  expect(details.scrollTop).toBe(0)
})

test('compares checked values, gain and warnings before switching', () => {
  const summit = 'SummitOfTheNorthernMountainBeyondTheHarbour'
  review([shared], summit)
  expect(chooser().textContent).toContain('Route 1')
  const dialog = compare()
  expect(dialog).toBeInstanceOf(HTMLDialogElement)
  expect(dialog.open).toBe(true)
  const choices = within(dialog)
  choices.getByRole('heading', { name: 'Compare routes' })
  const first = choices.getByRole('button', { name: /^Route 1/, current: true })
  const stretch = choices.getByRole('button', { name: /^Route 2/, current: false })
  for (const value of ['3 zones', 'Extra time +2 min', 'Within time limit', 'Zone data is stale', shared, second]) {
    expect(choices.getByRole('button', { name: name => name.includes(value) })).toBe(first)
  }
  for (const value of ['1 zone', 'Extra time +5 min', 'Over time limit', 'The extra time adds zone ' + summit + '.', alternative]) {
    expect(choices.getByRole('button', { name: name => name.includes(value) })).toBe(stretch)
  }
  for (const [label, warning] of [['Stop 1 · Zones 1–2', shared], ['Stop 2 · Zone 3', second]] as const) {
    const heading = within(first).getByText(label)
    within(heading.parentElement!).getByText(warning)
    expect(within(first).getAllByText(warning)).toHaveLength(1)
  }
  expect(first.textContent).toContain(limit)
  expect(stretch.textContent).toContain(limit)
  expect(dialog.textContent).not.toContain('439')
})

test.each(['Close', 'Escape', 'current route'])('%s keeps the reviewed zone and returns focus', action => {
  const { edit } = review()
  click('Zone 2, Beacon')
  const dialog = compare()
  expect(dialog.contains(document.activeElement)).toBe(true)
  if (action === 'Escape') {
    // jsdom does not dispatch the native cancel event for Escape.
    if (fireEvent.keyDown(document.activeElement!, { key: 'Escape' }) &&
        fireEvent(dialog, new Event('cancel', { cancelable: true })) && dialog.open) {
      dialog.close()
    }
  } else {
    const name = action === 'Close' ? 'Close route comparison' : /^Route 1/
    fireEvent.click(within(dialog).getByRole('button', { name }))
  }
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(document.activeElement).toBe(chooser())
  expectSelection('Beacon', shared)
  expectMap(['Pier', 'Beacon', 'Oak'], 3)
  expect(edit).not.toHaveBeenCalled()
})

test('switching replaces the route, pins and stale data warning and resets the selected stop', () => {
  const { edit } = review()
  expectMap(['Pier', 'Beacon', 'Oak'], 3)
  click('Zone 2, Beacon')
  expectSelection('Beacon', shared)
  expect(screen.getByText(/Zone data is stale/i)).toBeTruthy()
  choose(2)
  expectMap(['Summit'], 2)
  expect(screen.queryByRole('button', { pressed: true })).toBeNull()
  expect(screen.queryByText(/Zone data is stale/i)).toBeNull()
  expect(screen.queryByText(shared)).toBeNull()
  const hillRow = screen.getByRole('button', { name: /Stop 1 · Zone 1/ })
  within(hillRow).getByText(alternative)
  expect(screen.getByText('1 zone')).toBeTruthy()
  click('Zone 1, Summit')
  expectSelection('Summit', alternative)
  choose(1)
  expectMap(['Pier', 'Beacon', 'Oak'], 3)
  expect(screen.getByText(/Zone data is stale/i)).toBeTruthy()
  expect(screen.queryByText(alternative)).toBeNull()
  screen.getByRole('button', { name: /Stop 1 · Zones 1–2/ })
  screen.getByRole('button', { name: /Stop 2 · Zone 3/ })
  expect(screen.getByText('3 zones')).toBeTruthy()
  expect(edit).not.toHaveBeenCalled()
  click('Back to edit')
  expect(edit).toHaveBeenCalledTimes(1)
})

test('an uncrowded overview shows the zone name on the map before selection', () => {
  review()
  choose(2)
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
  choose(2)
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
  choose(2)
  const details = screen.getByRole('region', { name: 'Route details' })
  expect(details.textContent).toMatch(/over time limit|exceeds your additional-time limit/i)
  expect(details.textContent).not.toContain('439')
})

test('the decorative zone number scales with text even when the map key fixes spacing', () => {
  review()
  const key = within(screen.getByRole('group', { name: 'Map key' }))
  const number = within(key.getByText('Zone')).getByText('1')
  expect(number.getAttribute('aria-hidden')).toBe('true')
  expect([...number.classList]).toEqual(expect.arrayContaining(['min-w-[1.25em]', 'min-h-[1.25em]', 'leading-none']))
})

test('shows a matching walk key only on the alternative with a visible walk', () => {
  review(undefined, undefined, true)
  const key = () => within(screen.getByRole('group', { name: 'Map key' }))
  expect(key().queryByText('Walk')).toBeNull()
  choose(2)
  const sample = key().getByText('Walk').querySelector('line')!
  const walk = screen.getByLabelText('Walk to zone 1 and back')
  for (const attr of ['stroke', 'stroke-width', 'stroke-dasharray', 'stroke-linecap']) {
    expect(sample.getAttribute(attr)).toEqual(walk.getAttribute(attr) ?? walk.parentElement!.getAttribute(attr))
  }
  choose(1)
  expect(key().queryByText('Walk')).toBeNull()
})

test('selecting either shared zone highlights the same complete walk and preserves its notice', () => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  const report = parse(JSON.stringify({
    candidateLimitNotice: '',
    routes: [[{ zone: 810, additionalZones: [102], notices: [shared] }]],
    routeInfo: [{ stretch: false, zoneDataStale: false, map: {
      legs: [{ shape: [start, quay] }, { shape: [quay, end] }],
      zones: [
        { id: 810, name: 'Pier', ...hill, stop: quay, walk: { outbound: [quay, hill], return: [hill, quay] } },
        { id: 102, name: 'Beacon', ...park, stop: quay, walk: { outbound: [quay, hill, park], return: [park, hill, quay] } },
      ],
    } }],
  }), 'service')
  const { container } = render(<RecommendedRoute report={report} onEdit={vi.fn()} />)
  const label = 'Walk to zones 1–2 and back'
  expect(screen.getByLabelText(label).getAttribute('stroke-width')).toBe('3')
  click('Zone 1, Pier')
  const detail = screen.getByLabelText(label).getAttribute('points')
  for (const name of ['Pier', 'Beacon']) {
    if (name === 'Beacon') click('Next zone')
    expect(screen.getByText(shared)).toBeTruthy()
    expect(container.querySelectorAll('polyline[stroke-dasharray]:not([aria-hidden])')).toHaveLength(1)
    expect(screen.getByRole('img', { name: /Walk to zones 1–2 and back/ })).toBeTruthy()
    const trace = screen.getByLabelText(label)
    expect(trace.getAttribute('points')).toBe(detail)
    expect(trace.getAttribute('stroke-width')).toBe('4')
    const anchors = ['circle[r="5"]', '[data-zone-id="810"]', '[data-zone-id="102"]']
    expect(trace.getAttribute('points')!.split(' ')).toEqual(anchors.map(selector =>
      ['cx', 'cy'].map(attr => container.querySelector(selector)!.getAttribute(attr)).join(',')))
  }
})

function renderAdjacentWalks() {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  function pair(id: number, direction: number) {
    const near = { ...quay, latitude: quay.latitude + direction * 0.0004 }
    const far = { ...quay, latitude: quay.latitude + direction * 0.0008 }
    return [[quay, near], [quay, near, far]].map((outbound, i) => ({
      id: id + i, name: 'Point ' + (id + i), ...outbound.at(-1)!, stop: quay,
      walk: { outbound, return: [...outbound].reverse() },
    }))
  }
  const legs = [{ shape: [start, quay] }, { shape: [quay, end] }]
  const info = { stretch: false, zoneDataStale: false, additionalTimeSeconds: '120' }
  const report = parse(JSON.stringify({
    candidateLimitNotice: '',
    routes: [
      [{ zone: 1, additionalZones: [2], notices: [shared] }, { zone: 3, additionalZones: [4], notices: [second] }],
      [{ zone: 5, additionalZones: [6], notices: [alternative] }],
    ],
    routeInfo: [
      { ...info, map: { legs, zones: [...pair(1, 1), ...pair(3, -1)] } },
      { ...info, map: { legs, zones: pair(5, 1) } },
    ],
  }), 'service')
  render(<RecommendedRoute report={report} onEdit={vi.fn()} />)
  const trace = (range: string) => screen.getByLabelText('Walk to zones ' + range + ' and back')
  return trace
}

test.each([2, 1])('after Fit route, tapping member %i restores the shared walk and warning', member => {
  const trace = renderAdjacentWalks()
  const points = () => trace('1–2').getAttribute('points')
  const overview = points()
  click('Zone 2, Point 2')
  const detail = points()
  expect(detail).not.toBe(overview)
  click('Fit route')
  expect(points()).toBe(overview)
  expectSelection('Point 2', shared)
  click('Zone ' + member + ', Point ' + member)
  expectSelection('Point ' + member, shared)
  expect(trace('1–2').getAttribute('stroke-width')).toBe('4')
  expect(points()).toBe(detail)
})

test('adjacent shared walks at one car keep separate focus and notices through Fit and route changes', () => {
  const trace = renderAdjacentWalks()
  const firstOverview = trace('1–2').getAttribute('points')
  function select(index: number, id: number, notice: string) {
    const overview = trace('1–2').getAttribute('points')
    const pin = screen.getByLabelText('Zone ' + index + ', Point ' + id)
    pin.focus()
    fireEvent.click(pin)
    expect(document.activeElement).toBe(pin)
    const range = index <= 2 ? '1–2' : '3–4'
    const check = () => {
      expectSelection('Point ' + id, notice)
      expect(screen.getByRole('img', { name: /Driving route/ }).getAttribute('aria-label')).toContain('Walk to zones ' + range)
      expect(screen.getAllByLabelText(/^Walk to zones/).at(-1)).toBe(trace(range))
      expect(trace(range).getAttribute('stroke-width')).toBe('4')
      if (id <= 4) expect(trace(index <= 2 ? '3–4' : '1–2').getAttribute('stroke-width')).toBe('3')
    }
    check()
    const ys = trace(range).getAttribute('points')!.split(' ').map(p => Number(p.split(',')[1]))
    expect(ys).toHaveLength(3)
    expect((ys[0]! - ys[2]!) * (index <= 2 ? 1 : -1)).toBeGreaterThan(150)
    const fit = screen.getByLabelText('Fit route')
    fit.focus()
    fireEvent.click(fit)
    expect(document.activeElement).toBe(fit)
    expect(trace('1–2').getAttribute('points')).toBe(overview)
    check()
  }
  select(2, 2, shared)
  select(3, 3, second)
  choose(2)
  expect(screen.getAllByLabelText(/^Walk to zones/)).toHaveLength(1)
  expect(screen.queryByRole('button', { pressed: true })).toBeNull()
  select(2, 6, alternative)
  choose(1)
  expect(screen.queryByRole('button', { pressed: true })).toBeNull()
  expect(trace('1–2').getAttribute('points')).toBe(firstOverview)
  select(4, 4, second)
  select(1, 1, shared)
})
