import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import RouteMap from './RouteMap'
import { fetchJourney } from './journey'
import { parse } from './StopReview'

afterEach(() => {
  cleanup()
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

const stop = { latitude: 0, longitude: 179.999 }
const target = { latitude: 0, longitude: -179.999 }
const bend = { ...stop, latitude: 0.003 }
const outbound = [stop, { ...stop, latitude: 0.0001 }, bend, { ...target, latitude: 0.003 }, target]
const zone = { id: 1, name: 'East', stop, ...target }
const checked = { ...zone, walk: { outbound, return: [...outbound].reverse() } }
const locations = [{ ...stop, longitude: 179.99 }, stop]
const journey = { locations, legs: [{ shape: locations, warned: false }], zone_data_stale: false }

function path() {
  const walk = screen.getByLabelText('Walk to zone 1 and back')
  expect(walk.getAttribute('stroke-dasharray')).toBeTruthy()
  expect(walk.getAttribute('fill')).toBe('none')
  return walk.getAttribute('points')!.split(' ').map(pair => pair.split(',').map(Number) as [number, number])
}

test.each([false, true])('fits the entire retrace across the dateline and preserves approaches (tiles %s)', tiled => {
  vi.stubEnv('VITE_LOCAL_MAP_TILES', String(tiled))
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  const { container, rerender } = render(<RouteMap journey={journey} zones={[checked]} />)
  const overview = path()
  rerender(<RouteMap journey={journey} zones={[checked]} active={0} />)
  const detail = path()
  for (const shape of [overview, detail]) {
    expect(shape).toHaveLength(5)
    for (const [x, y] of shape) {
      expect(x).toBeGreaterThan(0)
      expect(x).toBeLessThan(268)
      expect(y).toBeGreaterThan(0)
      expect(y).toBeLessThan(280)
    }
    expect(shape[1]![1]).toBeLessThan(shape[0]![1])
    expect(shape[1]![1]).toBeGreaterThan(shape[2]![1])
    expect(shape[4]![0]).toBeGreaterThan(shape[0]![0])
  }
  expect(detail[0]![1] - detail[2]![1]).toBeGreaterThan(overview[0]![1] - overview[2]![1])
  const coords = (selector: string) => ['cx', 'cy'].map(key => Number(container.querySelector(selector)!.getAttribute(key)))
  expect(detail[0]).toEqual(coords('circle[r="5"]'))
  expect(detail.at(-1)).toEqual(coords('[data-zone-id="1"]'))
  expect(screen.getByText('Stop').parentElement!.getAttribute('transform')).not.toBe('translate(' + detail[0]!.join(',') + ')')
  fireEvent.click(screen.getByLabelText('Zoom in'))
  expect(path()[2]![1]).toBeLessThan(0)
  expect(path()).toHaveLength(5)
  fireEvent.click(screen.getByLabelText('Fit route'))
  expect(path()).toEqual(overview)
})

function observeSize() {
  let resize: (width: number, height: number) => void
  vi.stubGlobal('ResizeObserver', class {
    constructor(callback: ResizeObserverCallback) {
      resize = (width, height) => act(() => {
        callback([{ contentRect: { width, height } } as ResizeObserverEntry], this as unknown as ResizeObserver)
      })
    }
    observe() {}
    disconnect() {}
  })
  return (width: number, height: number) => resize(width, height)
}

// Map rectangles measured at 740 × 360 with 100%, 150% and 200% text.
// jsdom has no hit testing, so also check the CSS spacing and offsets.
test.each([[370, 324], [332, 306], [196, 352]] as const)('a selected 30 m walk clears Fit and zoom at %i × %i', (w, h) => {
  const resize = observeSize()
  const end = { ...stop, longitude: stop.longitude + 0.00027 }
  const walk = { outbound: [stop, end], return: [end, stop] }
  render(<RouteMap journey={journey} zones={[{ ...zone, ...end, walk }]} active={0} />)
  resize(w, h)
  const pin = screen.getByLabelText('Zone 1, East')
  const fit = screen.getByRole('button', { name: 'Fit route' })
  const zoomIn = screen.getByRole('button', { name: 'Zoom in' })
  const out = screen.getByRole('button', { name: 'Zoom out' })
  const controls = fit.parentElement!
  expect([...controls.classList]).toEqual(expect.arrayContaining(['[--spacing:4px]', 'right-2', 'top-3', 'gap-2', 'text-xl']))
  for (const button of [fit, zoomIn, out]) {
    expect(controls.contains(button)).toBe(true)
    expect(button.classList.contains('size-11')).toBe(true)
    // At 200% a minus text node used to intercept the bottom of Zoom in.
    // Only the rectangular button should participate in hit testing.
    expect(button.textContent).toBe('')
    const icon = button.querySelector('svg[aria-hidden="true"]')
    expect(icon?.classList.contains('pointer-events-none')).toBe(true)
    expect(button.classList.contains('rounded-full')).toBe(false)
    expect(button.parentElement!.classList.contains('overflow-hidden')).toBe(false)
  }
  expect(out.previousElementSibling!.classList.contains('h-px')).toBe(true)
  expect([...pin.classList]).toEqual(expect.arrayContaining(['[--spacing:4px]', 'size-11', '-translate-1/2']))
  expect(parseFloat(pin.style.left) + 22 <= w - 52 || parseFloat(pin.style.top) - 22 >= 153).toBe(true)
  const width = () => path()[1]![0] - path()[0]![0]
  const before = width()
  expect(before).toBeCloseTo(w - 124)
  fireEvent.click(zoomIn)
  expect(width()).toBeCloseTo(before * 2)
  // Chrome can redirect touches near Zoom out to the enlarged route line.
  const map = screen.getByRole('img', { name: /^Driving route/ })
  expect(map.classList.contains('*:pointer-events-none')).toBe(true)
  fireEvent.click(out)
  expect(width()).toBeCloseTo(before)
  fireEvent.click(out)
  expect(width()).toBeCloseTo(before / 2)
})

test('selecting a short walk leaves visible dashes between the car and zone dots', () => {
  const end = { ...stop, latitude: 0.0001 }
  const walk = { outbound: [stop, end], return: [end, stop] }
  const zones = [{ ...zone, ...end, walk }]
  const { rerender } = render(<RouteMap journey={journey} zones={zones} />)
  const overview = path()
  rerender(<RouteMap journey={journey} zones={zones} active={0} />)
  const line = path()
  // Two dash periods plus the endpoint radii must fit on this 11 m walk.
  expect(line[0]![1] - line[1]![1]).toBeGreaterThan(40)
  fireEvent.click(screen.getByLabelText('Fit route'))
  expect(path()).toEqual(overview)
  rerender(<RouteMap journey={journey} zones={zones} />)
  rerender(<RouteMap journey={journey} zones={zones} active={0} />)
  expect(path()).toEqual(line)
})

test('a short shared approach keeps two dash periods between anchors through rotation', () => {
  const resize = observeSize()
  const car = { latitude: 0, longitude: 0 }
  const near = { ...car, longitude: 0.0001 }
  const far = { ...car, longitude: 0.0027 }
  const drive = [{ ...car, longitude: -0.02 }, car]
  const zones = [[car, near], [car, near, far]].map((outbound, i) => ({
    id: i + 1, name: 'East', stop: car, ...outbound.at(-1)!,
    walk: { outbound, return: [...outbound].reverse() },
  }))
  const props = { journey: { ...journey, locations: drive, legs: [{ shape: drive, warned: false }] },
    zones, visits: [{ first: 0, count: 2 }], onZone: vi.fn() }
  const { container, rerender } = render(<RouteMap {...props} active={0} />)
  const trace = () => screen.getByLabelText('Walk to zones 1–2 and back').getAttribute('points')!
    .split(' ').map(pair => pair.split(',').map(Number))
  for (const [width, height] of [[320, 224], [284, 320], [320, 224]] as const) {
    resize(width, height)
    const detail = trace()
    expect(detail).toHaveLength(3)
    expect.soft(detail[1]![0]! - detail[0]![0]!).toBeGreaterThan(40)
    expect(detail[0]![0]!).toBeGreaterThan(0)
    expect(detail[1]![0]!).toBeLessThan(width)
    for (const [selector, point] of [['circle[r="5"]', detail[0]], ['[data-zone-id="1"]', detail[1]]] as const) {
      const dot = container.querySelector(selector)!
      expect(['cx', 'cy'].map(key => Number(dot.getAttribute(key)))).toEqual(point)
    }
    fireEvent.click(screen.getByLabelText('Fit route'))
    expect(trace()[2]![0]!).toBeLessThan(width)
    fireEvent.click(screen.getByLabelText('Zone 1, East'))
    expect(trace()).toEqual(detail)
  }
  rerender(<RouteMap {...props} active={1} />)
  expect(trace()[0]![0]!).toBeGreaterThan(0)
  expect(trace()[2]![0]!).toBeLessThan(320)
})

test('only enabled zone selection restores walk detail from overflow after Fit route', () => {
  const zones = [...Array.from({ length: 60 }, (_, i) => ({ ...zone, id: i + 2 })), checked]
  const props = { journey, zones, active: 60 }
  const onZone = vi.fn()
  const onPick = vi.fn()
  const { rerender } = render(<RouteMap {...props} />)
  const points = () => screen.getByLabelText('Walk to zone 61 and back').getAttribute('points')
  const detail = points()
  fireEvent.click(screen.getByLabelText('Fit route'))
  const overview = points()
  expect(overview).not.toBe(detail)
  const select = () => fireEvent.click(screen.getByText('Zone 61, East'))
  select()
  expect(points()).toBe(overview)
  rerender(<RouteMap {...props} onPick={onPick} onZone={onZone} />)
  select()
  expect(onPick).toHaveBeenCalledWith(stop)
  expect(onZone).not.toHaveBeenCalled()
  expect(points()).toBe(overview)
  rerender(<RouteMap {...props} onZone={onZone} />)
  select()
  expect(onZone).toHaveBeenCalledWith(60)
  expect(points()).toBe(detail)
})

test('keeps walks separate and drops geometry when the next route has no walk', () => {
  const second = { ...checked, id: 2, name: 'West', ...stop, stop: target,
    walk: { outbound: checked.walk.return, return: outbound } }
  const { rerender } = render(<RouteMap journey={journey} zones={[checked, second]} />)
  expect(screen.getByLabelText('Walk to zone 2 and back').getAttribute('points')!.split(' ')).toHaveLength(5)
  expect(path()).toHaveLength(5)
  rerender(<RouteMap journey={journey} zones={[zone]} />)
  expect(screen.queryAllByLabelText(/Walk to zone/)).toHaveLength(0)
  expect(document.querySelectorAll('polyline')).toHaveLength(2)
})

test('paints the selected overlapping walk above other walks and below private marks', () => {
  const marked = [
    { kind: 'way', osm_type: 'w', osm_id: '1', from: 0, to: 1 },
    { kind: 'barrier', osm_type: 'n', osm_id: '2', from: 0, to: 1, at: stop },
  ] as const
  const route = { ...journey, legs: [{ shape: locations, warned: true, marked: [...marked] }] }
  const zones = [checked, { ...checked, id: 2 }]
  const { rerender } = render(<RouteMap journey={route} zones={zones} active={0} />)
  for (const active of [0, 1]) {
    rerender(<RouteMap journey={route} zones={zones} active={active} />)
    const layers = screen.getAllByLabelText(/^(Walk to zone|Private stretch|Private gate)/)
    expect(layers.map(el => el.getAttribute('aria-label'))).toEqual([
      'Walk to zone ' + (2 - active) + ' and back', 'Walk to zone ' + (active + 1) + ' and back',
      'Private stretch 1', 'Private gate 2',
    ])
    expect(layers[1]!.getAttribute('stroke-width')).toBe('4')
  }
})

test('the private stripe paints over a selected walk crossing the interior of a marked drive', async () => {
  const car = { latitude: 0, longitude: 0 }
  const north = { ...car, latitude: 0.002 }
  const west = { latitude: 0.001, longitude: -0.001 }
  const east = { ...west, longitude: 0.001 }
  const shape = [car, west, east]
  const leg = { shape, warned: true, marked: [{ kind: 'way', osm_type: 'w', osm_id: 7, from: 1, to: 2 }] }
  const zones = [{ id: 1, name: 'North', stop: car, ...north, walk: { outbound: [car, north], return: [north, car] } }]
  const report = (drive: unknown) => parse(JSON.stringify({
    routes: [[{ zone: 1, notices: [] }]], candidateLimitNotice: '',
    routeInfo: [{ stretch: false, zoneDataStale: false, map: { legs: [drive], zones } }],
  }), 'service')
  // Only journeys can carry markings. Validate the two inputs separately.
  expect(() => report(leg)).toThrow()
  const map = report({ shape }).routeInfo![0]!.map!
  vi.stubGlobal('fetch', vi.fn(async () => Response.json({
    locations: [car, east], legs: [leg], zone_data_stale: false,
  })))
  const drive = await fetchJourney({ origin: car, destination: east }, new AbortController().signal, '1')
  const { container } = render(<RouteMap journey={drive} zones={map.zones} active={0} />)
  const stripe = screen.getByLabelText('Private stretch 1')
  const walk = screen.getByLabelText('Walk to zone 1 and back')
  const [[x, bottom], [topX, top]] = path() as [[number, number], [number, number]]
  const [[left, y], [right, endY]] = stripe.getAttribute('points')!.split(' ').map(pair =>
    pair.split(',').map(Number)) as [[number, number], [number, number]]
  expect(topX).toBe(x)
  expect(endY).toBe(y)
  expect(left < x && x < right && top < y && y < bottom).toBe(true)
  expect(walk.compareDocumentPosition(stripe) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(stripe.getAttribute('stroke')).toBe('url(#' + container.querySelector('pattern')!.id + ')')
})
