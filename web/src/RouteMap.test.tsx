import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import type { Journey } from './journey'
import RouteMap from './RouteMap'

afterEach(cleanup)

test('a loop returning past the start keeps its car stop clear of endpoint labels', () => {
  const point = (latitude: number, longitude: number) => ({ latitude, longitude })
  const a = point(0, 0), b = point(0, 0.01), stop = point(0.001837, 0)
  const shape = [a, stop, point(0.001837, 0.0025), point(-0.001837, 0.0025), point(-0.001837, 0), a, b]
  render(<RouteMap journey={{ locations: [a, b], legs: [{ shape, warned: false }], zone_data_stale: false }}
    zones={[{ id: 1, name: 'Quay', ...point(0.002, 0.0003), stop }]} />)
  const [x, y] = points('Leg 1')[1]!
  const transform = screen.getByText('Start').parentElement!.getAttribute('transform')!
  const [left, top] = transform.slice(10, -1).split(',').map(Number)
  expect(Math.abs(left! - x!) > 31 || Math.abs(top! - y!) > 17).toBe(true)
})

test('a nearby zone cannot cover its separate car stop on the overview', () => {
  const stop = { latitude: 0, longitude: 0.005 }
  const shape = [{ ...stop, longitude: 0 }, stop, { ...stop, longitude: 0.01 }]
  const zone = { id: 8, name: 'Quay', ...stop, latitude: 0.0005, stop }
  render(<RouteMap journey={{ locations: [shape[0]!, shape[2]!], zone_data_stale: false,
    legs: [{ shape, warned: false }] }} zones={[zone]} />)
  const pin = screen.getByRole('button', { name: 'Zone 1, Quay' })
  const [x, y] = points('Leg 1')[1]!
  expect(screen.getByRole('img', { name: /Driving route/ }).querySelector(`circle[cx="${x}"][cy="${y}"]`)).toBeTruthy()
  expect(Math.hypot(parseFloat(pin.style.left) - x!, parseFloat(pin.style.top) - y!)).toBeGreaterThan(28)
})

test.each([[1, 262, false], [12, 262, false], [12, 220, false], [12, 240, true],
  [19, 262, false], [18, 220, false], [16, 240, true]] as const)(
  'keeps %i zones clear of controls at height %i with tiles %s', (count, height, tiles) => {
    vi.stubEnv('VITE_LOCAL_MAP_TILES', String(tiles))
    vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
    const point = (longitude: number) => ({ longitude, latitude: 0 })
    const shape = [point(0), point(0.013), point(0.014)]
    const zone = { id: 8, name: 'Quay', ...point(0.013), stop: point(0.013) }
    vi.stubGlobal('ResizeObserver', class {
      callback: ResizeObserverCallback
      constructor(callback: ResizeObserverCallback) { this.callback = callback }
      observe() {
        this.callback([{ contentRect: { width: 320, height } } as ResizeObserverEntry], this as unknown as ResizeObserver)
      }
      disconnect() {}
    })
    try {
      render(<RouteMap journey={{ locations: [point(0), point(0.014)], zone_data_stale: false,
        legs: [{ shape, warned: false }] }} zones={Array.from({ length: count }, (_, i) => ({
          ...zone, id: i + 8, longitude: zone.longitude + i * 0.000001,
        }))} />)
      const pins = screen.getAllByRole('button', { name: /^Zone / })
      expect(pins).toHaveLength(count)
      const placed: { x: number; y: number }[] = []
      for (const pin of pins) {
        const x = Number.parseFloat(pin.style.left)
        const y = Number.parseFloat(pin.style.top)
        expect(x + 22 <= 268 || y - 22 >= 153).toBe(true)
        for (const other of placed) expect(Math.hypot(x - other.x, y - other.y)).toBeGreaterThanOrEqual(44)
        placed.push({ x, y })
      }
    } finally {
      vi.unstubAllGlobals()
      vi.unstubAllEnvs()
    }
  })

const start = { latitude: 60, longitude: 179.99 }
const via = { latitude: 60, longitude: -179.99 }
const end = { latitude: 60.01, longitude: -179.99 }
const tiny = { ...start, longitude: 179.990001 }
const journey: Journey = {
  locations: [start, via, end],
  legs: [
    { shape: [start, tiny, via], warned: true, marked: [
      { kind: 'way', osm_type: 'w', osm_id: '9007199254740993', from: 0, to: 1 },
      { kind: 'barrier', osm_type: 'n', osm_id: '2', from: 0, to: 1, at: start },
    ] },
    { shape: [via, end], warned: false },
  ],
  zone_data_stale: false,
}

function points(label: string) {
  return screen.getByLabelText(label).getAttribute('points')!.split(' ').map(pair => pair.split(',').map(Number))
}

function privateRoad(segment: Element) {
  const leg = screen.getByLabelText('Leg 1')
  const stroke = segment.closest('[stroke]')?.getAttribute('stroke')
  expect(stroke).toBeTruthy()
  const pattern = screen.getByRole('img', { name: /Driving route/ }).querySelector('pattern')!
  expect(stroke).toBe('url(#' + pattern.id + ')')
  const [base, stripe] = pattern.querySelectorAll('rect')
  expect(base!.getAttribute('fill')).not.toBe(stripe!.getAttribute('fill'))
  expect(Number(stripe!.getAttribute('width'))).toBeLessThan(Number(base!.getAttribute('width')) / 2)
  expect(stroke).not.toBe(leg.closest('[stroke]')?.getAttribute('stroke'))
  expect(segment.closest('[stroke-dasharray]')).toBeNull()
  expect(segment.closest('[stroke-width]')?.getAttribute('stroke-width')).toBe('6')
  expect(leg.closest('[stroke-width]')?.getAttribute('stroke-width')).toBe('6')
  return stroke
}

function gateLine(number: number, before = [-6, 0], after = [6, 0]) {
  const gate = screen.getByLabelText('Private gate ' + number)
  expect(gate.localName).toBe('g')
  expect(gate.children).toHaveLength(1)
  const line = gate.children[0]!
  expect(line.localName, line.outerHTML).toBe('polyline')
  const path = line.getAttribute('points')!.trim().split(/\s+/).map(pair => pair.split(',').map(Number))
  const origin = path.findIndex(([x, y]) => x === 0 && y === 0)
  expect(origin).toBeGreaterThanOrEqual(0)
  for (const [side, target] of [[path.slice(0, origin + 1).reverse(), before], [path.slice(origin), after]] as const) {
    const tip = side.at(-1)!
    expect(tip[0]).toBeCloseTo(target[0]!)
    expect(tip[1]).toBeCloseTo(target[1]!)
    // Allow intermediate road vertices, but no excursions or backtracking.
    let length = 0
    for (let i = 1; i < side.length; i++) {
      length += Math.hypot(side[i]![0]! - side[i - 1]![0]!, side[i]![1]! - side[i - 1]![1]!)
    }
    expect(length).toBeCloseTo(Math.hypot(...target))
  }
  return privateRoad(line)
}

function press(name: string) {
  if (name.includes(' · ')) {
    const option = screen.getByRole<HTMLOptionElement>('option', { name })
    fireEvent.change(screen.getByLabelText('Jump to a private crossing'), { target: { value: option.value } })
    return
  }
  fireEvent.click(screen.getByRole('button', { name }))
}

test('fits across the dateline at local scale, preserving separate legs and inclusive private geometry', () => {
  render(<RouteMap journey={journey} />)
  const first = points('Leg 1')
  const second = points('Leg 2')
  expect(first).toHaveLength(3)
  expect(second).toHaveLength(2)
  expect(second[0]).toEqual(first[2])
  expect(Math.abs(second[0]![1]! - second[1]![1]!)).toBeGreaterThan(100)
  expect(points('Private stretch 1')).toEqual(first.slice(0, 2))
  expect(screen.getByLabelText('Private gate 2').getAttribute('transform')).toBe('translate(' + first[0]!.join(',') + ')')
  expect(screen.getByText('Private property')).toBeTruthy()
  for (const name of ['Start', 'Via 1', 'End']) expect(screen.getByText(name)).toBeTruthy()
})

test('inspects a tiny stretch and coincident gate, pans, zooms and restores the overview', () => {
  render(<RouteMap journey={journey} />)
  const initial = points('Leg 1')
  const stretch = screen.getByLabelText('Private stretch 1')
  expect(privateRoad(stretch)).toBe(gateLine(2, [0, 0]))
  expect(stretch.closest('svg')!.querySelector('circle[fill="none"]')).toBeNull()
  press('1 · Stretch · Leg 1 · From Start')
  privateRoad(screen.getByLabelText('Private stretch 1'))
  const detail = points('Private stretch 1')
  expect(detail[1]![0]! - detail[0]![0]!).toBeGreaterThan(100)
  press('2 · Gate · Leg 1 · At Start')
  expect(points('Leg 1')[0]).toEqual([160, 140])
  expect(screen.getByLabelText('Private gate 2').getAttribute('transform')).toBe('translate(160,140)')
  gateLine(2, [0, 0])
  press('Fit route')
  expect(points('Leg 1')).toEqual(initial)
  press('Zoom in')
  const zoomed = points('Leg 1')
  expect(zoomed).not.toEqual(initial)
  fireEvent.keyDown(screen.getByRole('img', { name: /Driving route/ }), { key: 'ArrowRight' })
  expect(points('Leg 1')).not.toEqual(zoomed)
  press('Fit route')
  expect(points('Leg 1')).toEqual(initial)
})

test('a single point stays finite and labelled without inventing access markings', () => {
  render(<RouteMap journey={{ locations: [start, start], legs: [{ shape: [start], warned: false }], zone_data_stale: false }} />)
  expect(points('Leg 1')).toEqual([[160, 140]])
  expect(screen.getByText('Start')).toBeTruthy()
  expect(screen.getByText('End')).toBeTruthy()
  expect(screen.queryByText('Private property')).toBeNull()
})

test('drag uses the displayed width and a different journey resets the camera', () => {
  const { rerender } = render(<RouteMap journey={journey} />)
  const map = screen.getByRole('img', { name: /Driving route/ })
  Object.assign(map, { setPointerCapture() {}, getBoundingClientRect: () => ({ width: 640 }) })
  const before = points('Leg 1')[0]!
  fireEvent.pointerDown(map, { isPrimary: true, pointerId: 3, clientX: 100, clientY: 100, button: 0 })
  fireEvent.pointerMove(map, { pointerId: 3, clientX: 120, clientY: 80 })
  expect(points('Leg 1')[0]).toEqual([before[0]! + 10, before[1]! - 10])
  rerender(<RouteMap journey={{ ...journey, zone_data_stale: true }} />)
  expect(points('Leg 1')[0]).toEqual(before)
})

function mapPoint([x, y]: [number, number]) {
  return { longitude: x / 10000, latitude: y / 10000 }
}

test('fallback endpoint labels leave the short private stretch visible', () => {
  const shape = ([[0, 0], [0, 34], [0, 38], [0, 60], [48, 60], [48, -60], [0, -60], [0, -36], [196, -36]] as [number, number][]).map(mapPoint)
  render(<RouteMap journey={{ locations: [shape[0]!, shape.at(-1)!], zone_data_stale: false, legs: [
    { shape, warned: true, marked: [{ kind: 'way', osm_type: 'w', osm_id: '1', from: 1, to: 2 }] },
  ] }} />)
  const stretch = points('Private stretch 1')
  expect(stretch).toEqual(points('Leg 1').slice(1, 3))
  const [bottom, top] = stretch
  for (const name of ['Start', 'End']) {
    const transform = screen.getByText(name).parentElement!.getAttribute('transform')!
    const [x, y] = transform.slice(10, -1).split(',').map(Number)
    // The label is 50 × 22 and the vertical road has a 3px stroke radius.
    expect(Math.abs(x! - bottom![0]!) >= 28 || y! + 14 <= top![1]! || y! - 14 >= bottom![1]!,
      name + ' ' + transform + ' overlaps ' + JSON.stringify(stretch)).toBe(true)
  }
})

test('a short private stretch beside Start leaves room for its label above', () => {
  const shape = ([[0, 0], [24, -6], [24, 6], [196, 0]] as [number, number][]).map(mapPoint)
  render(<RouteMap journey={{ locations: [shape[0]!, shape.at(-1)!], zone_data_stale: false, legs: [
    { shape, warned: true, marked: [{ kind: 'way', osm_type: 'w', osm_id: '1', from: 1, to: 2 }] },
  ] }} />)
  expect(screen.getByText('Start').parentElement!.getAttribute('transform')).toBe('translate(62,104)')
})

test('a gate at a right angle follows the road on both sides of the supplied point', () => {
  const shape = ([[0, 0], [100, 0], [100, 100]] as [number, number][]).map(mapPoint)
  render(<RouteMap journey={{ locations: [shape[0]!, shape.at(-1)!], zone_data_stale: false, legs: [
    { shape, warned: true, marked: [{ kind: 'barrier', osm_type: 'n', osm_id: '1', from: 0, to: 2, at: shape[1]! }] },
  ] }} />)
  expect(screen.getByLabelText('Private gate 1').getAttribute('transform')).toBe('translate(' + points('Leg 1')[1]!.join(',') + ')')
  gateLine(1, [-6, 0], [0, -6])
})

test('keeps a vertical private approach clear of the end label and uses the supplied barrier point', () => {
  const at = { ...end, latitude: 60.005 }
  render(<RouteMap journey={{ locations: [via, end], zone_data_stale: false, legs: [
    { shape: [via, at, end], warned: true, marked: [
      { kind: 'way', osm_type: 'w', osm_id: '4', from: 0, to: 2 },
      { kind: 'barrier', osm_type: 'n', osm_id: '5', from: 0, to: 1, at },
    ] },
  ] }} />)
  expect(points('Private stretch 1')).toEqual(points('Leg 1'))
  expect(gateLine(2, [0, 6], [0, -6])).toBe(privateRoad(screen.getByLabelText('Private stretch 1')))
  expect(screen.getByLabelText('Private gate 2').getAttribute('transform')).toBe('translate(' + points('Leg 1')[1]!.join(',') + ')')
  expect(screen.getByText('End').parentElement!.getAttribute('transform')).not.toBe('translate(160,94)')
})

test('a point-only gate follows its diagonal road segment without colouring the whole leg', () => {
  const a = { latitude: 0, longitude: 0 }
  const bend = { ...a, longitude: 0.01 }
  const at = { latitude: 0.005, longitude: 0.02 }
  const b = { latitude: 0.01, longitude: 0.03 }
  render(<RouteMap journey={{ locations: [a, b], zone_data_stale: false, legs: [
    { shape: [a, bend, at, b], warned: true, marked: [
      { kind: 'barrier', osm_type: 'n', osm_id: '1', from: 1, to: 2, at },
    ] },
  ] }} />)
  expect(screen.queryByLabelText(/Private stretch/)).toBeNull()
  expect(screen.getByLabelText('Private gate 1').getAttribute('transform')).toBe('translate(' + points('Leg 1')[2]!.join(',') + ')')
  const [, from, centre] = points('Leg 1')
  const angle = Math.atan2(centre![1]! - from![1]!, centre![0]! - from![0]!)
  const dx = 6 * Math.cos(angle), dy = 6 * Math.sin(angle)
  gateLine(1, [-dx, -dy], [dx, dy])
  press('1 · Gate · Leg 1 · In transit')
  expect(screen.getByLabelText('Private gate 1').getAttribute('transform')).toBe('translate(160,140)')
  gateLine(1, [-dx, -dy], [dx, dy])
})

test('names each crossing by leg and visible location, using the actual gate point', () => {
  const middle = { ...end, latitude: 60.005 }
  render(<RouteMap journey={{ ...journey, legs: [journey.legs[0]!, {
    shape: [via, middle, end], warned: true, marked: [
      { kind: 'way', osm_type: 'w', osm_id: '3', from: 0, to: 2 },
      { kind: 'barrier', osm_type: 'n', osm_id: '4', from: 0, to: 1, at: middle },
      { kind: 'way', osm_type: 'w', osm_id: '5', from: 1, to: 2 },
    ],
  }] }} />)
  for (const name of ['3 · Stretch · Leg 2 · Via 1 to End', '4 · Gate · Leg 2 · In transit', '5 · Stretch · Leg 2 · To End']) {
    expect(screen.getByRole('option', { name }).textContent).toBe(name)
  }
})

test('reveals the map on selection without moving keyboard focus', () => {
  render(<RouteMap journey={journey} />)
  const map = screen.getByRole('img', { name: /Driving route/ })
  const scrollIntoView = vi.fn()
  Object.assign(map, { scrollIntoView })
  const button = screen.getByLabelText('Jump to a private crossing')
  button.focus()
  fireEvent.change(button, { target: { value: '1' } })
  expect(scrollIntoView).toHaveBeenCalledWith({ block: 'nearest' })
  expect(document.activeElement).toBe(button)
})

test.each([{ offsets: [12] }, { offsets: [6, 18] }, { offsets: [12, 12] }])('keeps a 24px private road free of gate icons at $offsets', ({ offsets }) => {
  const point = (x: number) => ({ latitude: 0, longitude: x / 1000 })
  const shape = [0, 86, 110, 196].map(point)
  render(<RouteMap journey={{ locations: [point(0), point(196)], zone_data_stale: false, legs: [
    { shape, warned: true, marked: [
      { kind: 'way', osm_type: 'w', osm_id: '1', from: 1, to: 2 },
      ...offsets.map((x, i) => ({
        kind: 'barrier' as const, osm_type: 'n', osm_id: String(i + 2), from: 1, to: 2, at: point(86 + x),
      })),
    ] },
  ] }} />)
  const [a, b] = points('Private stretch 1')
  expect(b![0]! - a![0]!).toBeCloseTo(24)
  for (const [i, offset] of offsets.entries()) {
    const gate = screen.getByLabelText('Private gate ' + (i + 2))
    const [x, y] = gate.getAttribute('transform')!.slice(10, -1).split(',').map(Number)
    expect(x).toBeCloseTo(a![0]! + offset)
    expect(y).toBeCloseTo(140)
    expect(gateLine(i + 2)).toBe(privateRoad(screen.getByLabelText('Private stretch 1')))
  }
})

test('matches the legend and surrounding private roads at the gate through zoom', () => {
  const point = (x: number, y = 0) => ({ longitude: x / 1000, latitude: y / 1000 })
  const corner = point(-54, 54)
  const shape = [point(-98), point(-12), point(12), corner, point(54, 54), point(54, -54), point(-54, -54), corner, point(98)]
  render(<RouteMap journey={{ locations: [point(-98), point(98)], zone_data_stale: false, legs: [
    { shape, warned: true, marked: [
      { kind: 'way', osm_type: 'w', osm_id: '1', from: 1, to: 2 },
      { kind: 'barrier', osm_type: 'n', osm_id: '2', from: 1, to: 2, at: point(0) },
      { kind: 'way', osm_type: 'w', osm_id: '3', from: 3, to: 7 },
    ] },
  ] }} />)
  expect(points('Private stretch 1')).toEqual([[148, 140], [172, 140]])
  const gate = screen.getByLabelText('Private gate 2')
  expect(gate.getAttribute('transform')).toBe('translate(160,140)')
  const colour = gateLine(2)
  expect(privateRoad(screen.getByLabelText('Private stretch 1'))).toBe(colour)
  expect(privateRoad(screen.getByLabelText('Private stretch 3'))).toBe(colour)
  const key = screen.getByText('Private property').querySelector('svg')!
  expect(key.querySelector('circle, path')).toBeNull()
  expect(key.children).toHaveLength(1)
  expect(privateRoad(key.querySelector('line')!)).toBe(colour)
  press('Zoom in')
  expect(gateLine(2)).toBe(colour)
})

test('does not call gates at rounded leg endpoints in transit', () => {
  const a = { latitude: 58, longitude: 12 }
  const b = { latitude: 58, longitude: 13 }
  render(<RouteMap journey={{ locations: [a, b], zone_data_stale: false, legs: [
    { shape: [a, b], warned: true, marked: [
      { kind: 'barrier', osm_type: 'n', osm_id: '1', from: 0, to: 1, at: { ...a, latitude: 58.0000001 } },
      { kind: 'barrier', osm_type: 'n', osm_id: '2', from: 0, to: 1, at: { ...b, longitude: 12.9999999 } },
    ] },
  ] }} />)
  expect(screen.queryAllByText(/In transit/)).toHaveLength(0)
  expect(screen.getByText(/Gate · Leg 1 · Near Start/)).toBeTruthy()
  expect(screen.getByText(/Gate · Leg 1 · Near End/)).toBeTruthy()
})
