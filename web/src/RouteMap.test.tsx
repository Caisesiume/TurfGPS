import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import type { Journey } from './journey'
import RouteMap from './RouteMap'

afterEach(cleanup)

test.each([false, true])('picks the displayed point across the dateline and the keyboard center (tiles %s)', tiled => {
  vi.stubEnv('VITE_LOCAL_MAP_TILES', String(tiled))
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  try {
    const pick = vi.fn()
    const { rerender } = render(<RouteMap journey={journey} onPick={pick} />)
    const map = screen.getByRole('img', { name: /Enter/ })
    Object.assign(map, { getBoundingClientRect: () => ({ left: 10, top: 20, width: 640, height: 560 }) })
    const [x, y] = points('Leg 2')[1]!
    const tap = { pointerId: 1, clientX: 10 + x! * 2, clientY: 20 + y! * 2 }
    fireEvent.pointerDown(map, tap)
    fireEvent.pointerUp(map, tap)
    expect(pick).toHaveBeenCalledWith({ latitude: expect.closeTo(end.latitude, 8), longitude: expect.closeTo(end.longitude, 8) })
    fireEvent.click(screen.getByLabelText('Zoom in'))
    fireEvent.keyDown(map, { key: 'ArrowRight' })
    const before = points('Leg 2')
    fireEvent.keyDown(map, { key: 'Enter' })
    expect(pick).toHaveBeenCalledTimes(2)
    const preview = pick.mock.calls[1]![0]
    expect(preview.longitude).toBeLessThan(-179)
    rerender(<RouteMap journey={journey} onPick={pick} preview={preview} />)
    expect(points('Leg 2')).toEqual(before)
    expect(screen.getByRole('img', { name: 'Stop preview' })).toBeTruthy()
    const pointer = map.querySelector('line[stroke-dasharray]')!
    expect(Number(pointer.getAttribute('x1'))).toBeCloseTo(160)
    expect(Number(pointer.getAttribute('y1'))).toBeCloseTo(140)
    expect(screen.getByText('Private property')).toBeTruthy()
  } finally {
    vi.unstubAllGlobals()
    vi.unstubAllEnvs()
  }
})

test('picks the nearest exact car stop on overlapping dots and across the active badge', () => {
  const point = (longitude: number) => ({ longitude, latitude: 0 })
  const shape = [point(11), point(11.04)]
  const drive = { ...journey, locations: shape, legs: [{ shape, warned: false }] }
  const zones = [11.0113456, 11.0123456].map((longitude, id) => ({
    id, name: 'Quay', ...point(11.02), stop: point(longitude),
  }))
  const pick = vi.fn()
  const { rerender } = render(<RouteMap journey={drive} zones={zones} onPick={pick} />)
  const map = screen.getByRole('img', { name: /Driving route/ })
  function tap(x: number, y: number) {
    const pointer = { pointerId: 1, clientX: Math.round(x), clientY: Math.round(y) }
    fireEvent.pointerDown(map, pointer)
    fireEvent.pointerUp(map, pointer)
  }
  const dot = map.querySelectorAll('circle[r="5"]')[1]!
  const x = Number(dot.getAttribute('cx')), y = Number(dot.getAttribute('cy'))
  tap(x, y)
  expect(pick).toHaveBeenLastCalledWith(zones[1]!.stop)
  tap(x + 8, y)
  expect(pick.mock.calls[1]![0].longitude).toBeGreaterThan(zones[1]!.stop.longitude)
  rerender(<RouteMap journey={drive} zones={zones} active={1} onPick={pick} />)
  const badge = screen.getByText('Stop').parentElement!.getAttribute('transform')!
  const [left, top] = badge.slice(10, -1).split(',').map(Number)
  tap(left! + 19, top! + 8)
  expect(pick).toHaveBeenLastCalledWith(zones[1]!.stop)
  // One zoom step from Fit puts the other car 9.8px underneath the badge.
  fireEvent.click(screen.getByLabelText('Fit route'))
  fireEvent.click(screen.getByLabelText('Zoom in'))
  const hidden = map.querySelector('circle[r="5"]')!
  const centre = Number(map.querySelectorAll('circle[r="5"]')[1]!.getAttribute('cx'))
  expect(centre - Number(hidden.getAttribute('cx'))).toBeCloseTo(9.8)
  tap(centre - 10, y)
  expect(pick).toHaveBeenNthCalledWith(4, zones[1]!.stop)
})

test('crowded private switchbacks leave diamonds and selectable stops outside the map', () => {
  vi.stubGlobal('ResizeObserver', class {
    constructor(private callback: ResizeObserverCallback) {}
    observe() {
      this.callback([{ contentRect: { width: 320, height: 174 } } as ResizeObserverEntry], this as unknown as ResizeObserver)
    }
    disconnect() {}
  })
  try {
    const shape = Array.from({ length: 17 }, (_, i) =>
      (i % 2 ? [0.03, -0.03] : [-0.03, 0.03]).map(longitude => ({ longitude, latitude: (i - 8) / 1000 }))).flat()
    const centre = { longitude: 0, latitude: 0 }
    const locations = [shape[0]!, centre, shape.at(-1)!, shape[0]!]
    const drive: Journey = { ...journey, locations, placed_stop_indices: [1, 2], legs: [
      { shape: [locations[0]!, centre], warned: false },
      { shape: [centre, ...shape], warned: true, marked: [{ kind: 'way', osm_type: 'w', osm_id: '1', from: 0, to: shape.length }] },
      { shape: locations.slice(2), warned: false },
    ] }
    const select = vi.fn()
    render(<RouteMap journey={drive} preview={centre} onPlaced={select} />)
    press('Zoom in')
    press('Zoom in')
    const viewport = screen.getByRole('img', { name: /Driving route/ }).parentElement!
    expect(screen.queryByText('Preview')).toBeNull()
    expect(viewport.querySelectorAll('path[fill="#ffedd5"]')).toHaveLength(2)
    for (const i of [1, 2]) {
      const button = screen.getByRole('button', { name: 'Your stop ' + i })
      expect(viewport.contains(button)).toBe(false)
      fireEvent.click(button)
      expect(select).toHaveBeenLastCalledWith(i - 1)
    }
  } finally {
    vi.unstubAllGlobals()
  }
})

test('placed stop buttons never share a target with each other or a zone when space runs out', () => {
  const locations = [start, ...Array.from({ length: 20 }, () => via), end]
  const drive = { ...journey, locations, placed_stop_indices: Array.from({ length: 20 }, (_, i) => i + 1),
    legs: locations.slice(1).map((p, i) => ({ shape: [locations[i]!, p], warned: false })) }
  const select = vi.fn()
  render(<RouteMap journey={drive} zones={[{ id: 8, name: 'Quay', ...end, stop: via }]} onPlaced={select} />)
  const zone = screen.getByRole('button', { name: 'Zone 1, Quay' })
  const targets = [{ x: parseFloat(zone.style.left), y: parseFloat(zone.style.top), half: 22 }]
  for (let i = 0; i < 20; i++) {
    const button = screen.getByRole('button', { name: 'Your stop ' + (i + 1) })
    fireEvent.click(button)
    expect(select).toHaveBeenLastCalledWith(i)
    if (!button.style.left) continue
    expect([...button.classList]).toEqual(expect.arrayContaining(['[--spacing:4px]', 'w-24', 'h-11', '-translate-1/2']))
    const x = parseFloat(button.style.left), y = parseFloat(button.style.top)
    for (const other of targets) {
      expect(Math.abs(x - other.x) >= 48 + other.half || Math.abs(y - other.y) >= 44).toBe(true)
    }
    targets.push({ x, y, half: 48 })
  }
  expect(targets.length).toBeGreaterThan(1)
  expect(targets.length).toBeLessThan(21)
})

function markerMap(placing: boolean) {
  const review = vi.fn(), pick = vi.fn()
  const zones = [{ id: 8, name: 'Quay', ...end, stop: via }]
  const props = { journey, zones, onZone: review }
  const { rerender } = render(<RouteMap {...props} onPick={placing ? pick : undefined} />)
  const marker = screen.getByRole('button', { name: 'Zone 1, Quay' })
  const map = screen.getByRole('img', { name: /^Driving route/ })
  const finger = { pointerType: 'touch', pointerId: 1, clientX: parseFloat(marker.style.left), clientY: parseFloat(marker.style.top) }
  const switchMode = () => rerender(<RouteMap {...props} onPick={placing ? undefined : pick} />)
  return { marker, map, finger, review, pick, switchMode }
}

test.each([false, true])('marker drag pans without activating and the next tap works (placing %s)', placing => {
  const { marker, finger, review, pick } = markerMap(placing)
  const x = () => points('Leg 1')[0]![0]!
  const before = x()
  const moved = { ...finger, clientX: finger.clientX - 40 }
  fireEvent.pointerDown(marker, finger)
  fireEvent.pointerMove(marker, moved)
  fireEvent.pointerUp(marker, moved)
  fireEvent.click(marker, { detail: 1 })
  expect(x()).toBeCloseTo(before - 40)
  expect(review).not.toHaveBeenCalled()
  expect(pick).not.toHaveBeenCalled()

  fireEvent.pointerDown(marker, moved)
  fireEvent.pointerUp(marker, moved)
  fireEvent.click(marker, { detail: 1 })
  expect(review.mock.calls).toEqual(placing ? [] : [[0]])
  expect(pick.mock.calls).toEqual(placing ? [[via]] : [])
})

test.each([false, true])('pinching from a marker to the map zooms without activating (placing %s)', placing => {
  const { marker, map, finger, review, pick } = markerMap(placing)
  const span = () => {
    const leg = points('Leg 1')
    return leg[2]![0]! - leg[0]![0]!
  }
  const before = span()
  const second = { ...finger, pointerId: 2, clientX: finger.clientX - 60 }
  const moved = { ...second, clientX: finger.clientX - 120 }
  fireEvent.pointerDown(marker, finger)
  fireEvent.pointerDown(map, second)
  fireEvent.pointerMove(map, moved)
  fireEvent.pointerUp(marker, finger)
  fireEvent.click(marker, { detail: 1 })
  fireEvent.pointerUp(map, moved)
  expect(span()).toBeCloseTo(before * 2)
  expect(review).not.toHaveBeenCalled()
  expect(pick).not.toHaveBeenCalled()
})

test.each([false, true])('a cancelled marker touch suppresses the follow-up click (placing %s)', placing => {
  const { marker, finger, review, pick } = markerMap(placing)
  fireEvent.pointerDown(marker, finger)
  fireEvent.pointerCancel(marker, finger)
  fireEvent.click(marker, { detail: 1 })
  expect(review).not.toHaveBeenCalled()
  expect(pick).not.toHaveBeenCalled()
})

test.each([false, true])('changing placement cancels a held marker but allows keyboard activation (placing %s)', placing => {
  const { marker, finger, review, pick, switchMode } = markerMap(placing)
  fireEvent.pointerDown(marker, finger)
  switchMode()
  fireEvent.pointerUp(marker, finger)
  fireEvent.click(marker, { detail: 1 })
  expect(review).not.toHaveBeenCalled()
  expect(pick).not.toHaveBeenCalled()
  fireEvent.click(marker, { detail: 0 })
  expect(review.mock.calls).toEqual(placing ? [[0]] : [])
  expect(pick.mock.calls).toEqual(placing ? [] : [[via]])
})

test('separates placed stops, vias and a zone with a shared car stop', () => {
  const locations = [start, via, end, via, start]
  const drive = { ...journey, locations, placed_stop_indices: [1, 3],
    legs: locations.slice(1).map((p, i) => ({ shape: [locations[i]!, p], warned: false })) }
  const pick = vi.fn(), review = vi.fn(), select = vi.fn()
  const props = { journey: drive, zones: [{ id: 8, name: 'Quay', ...end, stop: via }], onZone: review, onPlaced: select }
  const { rerender } = render(<RouteMap {...props} />)
  expect(screen.getByText('Via 1')).toBeTruthy()
  expect(screen.queryByText('Via 2')).toBeNull()
  const first = screen.getByRole('button', { name: 'Your stop 1' })
  const second = screen.getByRole('button', { name: 'Your stop 2' })
  expect(first.style.cssText).not.toEqual(second.style.cssText)
  fireEvent.click(second)
  expect(select).toHaveBeenCalledWith(1)
  const zone = screen.getByRole('button', { name: 'Zone 1, Quay' })
  fireEvent.click(zone)
  expect(review).toHaveBeenCalledWith(0)
  expect(pick).not.toHaveBeenCalled()
  rerender(<RouteMap {...props} onPick={pick} />)
  fireEvent.click(zone)
  expect(pick).toHaveBeenCalledWith(via)
  expect(review).toHaveBeenCalledTimes(1)
  const down = { pointerId: 3, clientX: 90, clientY: 80 }
  fireEvent.pointerDown(zone, down)
  fireEvent.pointerMove(zone, { ...down, clientX: 120 })
  fireEvent.pointerUp(zone, down)
  fireEvent.click(zone, { detail: 1 })
  expect(pick).toHaveBeenCalledTimes(1)
  const map = screen.getByRole('img', { name: /^Driving route/ })
  const other = { ...down, pointerId: 4, clientX: 180 }
  fireEvent.pointerDown(map, down)
  fireEvent.pointerDown(zone, other)
  fireEvent.pointerMove(zone, { ...other, clientX: 210 })
  fireEvent.pointerUp(map, down)
  fireEvent.pointerUp(zone, other)
  fireEvent.click(zone, { detail: 1 })
  expect(pick).toHaveBeenCalledTimes(1)
  fireEvent.pointerDown(zone, other)
  fireEvent.pointerUp(zone, other)
  fireEvent.click(zone, { detail: 1 })
  expect(pick).toHaveBeenCalledTimes(2)
  expect(pick).toHaveBeenLastCalledWith(via)
})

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

test('shared targets stay above the car, clear of the Stop badge and individually selectable', () => {
  const stop = { latitude: 0, longitude: 0.005 }
  const shape = [{ ...stop, longitude: 0 }, stop, { ...stop, longitude: 0.01 }]
  const drive = { locations: [shape[0]!, shape[2]!], zone_data_stale: false, legs: [{ shape, warned: false }] }
  const zones = [stop, stop, { ...stop, latitude: 0.00001 }].map((point, id) => ({
    ...point, id, name: 'Quay', stop,
  }))
  const review = vi.fn(), pick = vi.fn()
  const props = { journey: drive, zones, active: 0, onZone: review }
  const { rerender } = render(<RouteMap {...props} />)
  fireEvent.click(screen.getByLabelText('Fit route'))
  const map = screen.getByRole('img', { name: /Driving route/ })
  const [x, y] = points('Leg 1')[1]!
  const car = map.querySelector(`circle[r="5"][cx="${x}"][cy="${y}"]`)!
  const badge = screen.getByText('Stop').parentElement!.getAttribute('transform')!
  const [left, top] = badge.slice(10, -1).split(',').map(Number)
  expect(Math.abs(left! - x!) >= 28 || Math.abs(top! - y!) >= 19).toBe(true)
  const buttons = screen.getAllByRole('button', { name: /^Zone / })
  expect(buttons).toHaveLength(3)
  for (const [i, button] of buttons.entries()) {
    const anchor = map.querySelector(`circle[data-zone-id="${i}"]`)!
    expect(car.compareDocumentPosition(anchor) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(Number(anchor.getAttribute('cx'))).toBeCloseTo(x!)
    expect(Number(anchor.getAttribute('cy'))).toBeCloseTo(y! - (i === 2 ? 0.196 : 0))
    const leader = anchor.previousElementSibling!
    expect(leader.getAttribute('x1')).toBe(anchor.getAttribute('cx'))
    expect(leader.getAttribute('y1')).toBe(anchor.getAttribute('cy'))
    expect(Number(leader.getAttribute('x2'))).toBe(parseFloat(button.style.left))
    expect(Number(leader.getAttribute('y2'))).toBe(parseFloat(button.style.top))
    const distance = Math.hypot(parseFloat(button.style.left) - x!, parseFloat(button.style.top) - y!)
    expect(distance).toBeGreaterThanOrEqual(29)
    expect(distance).toBeLessThan(47)
    fireEvent.click(button)
    expect(review).toHaveBeenLastCalledWith(i)
    // Reselecting the active pin refocuses the map. Keep measuring the fitted route.
    fireEvent.click(screen.getByLabelText('Fit route'))
  }
  rerender(<RouteMap {...props} onPick={pick} />)
  for (const button of buttons) fireEvent.click(button)
  expect(pick.mock.calls).toEqual([[stop], [stop], [stop]])
  const tap = { pointerId: 1, clientX: left!, clientY: top! }
  fireEvent.pointerDown(map, tap)
  fireEvent.pointerUp(map, tap)
  expect(pick).toHaveBeenNthCalledWith(4, stop)
})

test('focus follows a recentered zone into overflow and back without activating a stale index', () => {
  const start = { latitude: 0, longitude: 0 }
  const pier = { latitude: 0, longitude: 0.01 }
  const shape = [start, pier]
  const drive = { ...journey, locations: shape, legs: [{ shape, warned: false }] }
  const zones = Array.from({ length: 61 }, (_, id) => ({
    id, name: String(id), ...(id ? pier : start), stop: id ? pier : start,
  }))
  const review = vi.fn()
  const props = { journey: drive, active: 0, onZone: review }
  const { rerender } = render(<RouteMap {...props} zones={zones} />)
  const target = () => screen.getByRole('button', { name: /, 60$/ })
  const offscreen = target()
  expect(offscreen.style.left).toBe('-44px')
  act(() => offscreen.focus())
  expect(target().style.left).toBe('')
  expect(document.activeElement === target()).toBe(true)
  rerender(<RouteMap {...props} zones={[zones[0]!, zones[60]!]} />)
  expect(parseFloat(target().style.left)).toBeGreaterThanOrEqual(22)
  expect(document.activeElement === target()).toBe(true)
  expect(review).not.toHaveBeenCalled()
  fireEvent.click(target())
  expect(review.mock.calls).toEqual([[1]])
  rerender(<RouteMap {...props} zones={[zones[0]!, zones[1]!]} />)
  expect(document.activeElement).toBe(document.body)
  rerender(<RouteMap {...props} zones={zones} />)
  expect(document.activeElement).toBe(document.body)
})

test('a full map keeps every coincident target selectable without stacking buttons', () => {
  const stop = { latitude: 0, longitude: 0.005 }
  const shape = [{ ...stop, longitude: 0 }, { ...stop, longitude: 0.01 }]
  const drive = { locations: shape, zone_data_stale: false, legs: [{ shape, warned: false }] }
  const zones = Array.from({ length: 60 }, (_, id) => ({
    id, name: 'Pier', ...stop, stop: { ...stop, latitude: id * 0.000001 },
  }))
  const review = vi.fn(), pick = vi.fn()
  const props = { journey: drive, zones, onZone: review }
  const { rerender } = render(<RouteMap {...props} />)
  const buttons = screen.getAllByRole('button', { name: /^Zone / })
  expect(buttons).toHaveLength(zones.length)
  // jsdom has no layout. Check the 44px Tailwind targets in both placements.
  for (const button of buttons) {
    if (button.style.left) expect(button.classList.contains('size-11')).toBe(true)
    else {
      expect(button.classList.contains('min-h-11')).toBe(true)
      expect(button.classList.contains('shrink-0')).toBe(true)
    }
  }
  const placed = buttons.filter(button => button.style.left)
  expect(placed.length).toBeGreaterThan(0)
  expect(placed.length).toBeLessThan(zones.length)
  for (const [i, button] of placed.entries()) {
    const x = parseFloat(button.style.left), y = parseFloat(button.style.top)
    expect(Math.hypot(x - 160, y - 140)).toBeGreaterThanOrEqual(29)
    for (const other of placed.slice(0, i)) {
      expect(Math.hypot(x - parseFloat(other.style.left), y - parseFloat(other.style.top))).toBeGreaterThanOrEqual(44)
    }
  }
  const last = screen.getByRole('button', { name: 'Zone 60, Pier' })
  fireEvent.click(last)
  expect(review).toHaveBeenCalledWith(59)
  rerender(<RouteMap {...props} onPick={pick} />)
  fireEvent.click(last)
  expect(pick).toHaveBeenCalledWith(zones[59]!.stop)
})

test.each([
  [320, 176, 6, false, 8], [320, 176, 2, true, 8],
  [390, 280, 6, true, 8], [412, 315.5, 6, true, 8],
  [320, 176, 5, true, 10], // Panning alone would clip Start.
] as const)('short drive keeps End clear at %i × %i with zone %i (focused %s)', (width, height, position, focused, end) => {
  vi.stubGlobal('ResizeObserver', class {
    constructor(private callback: ResizeObserverCallback) {}
    observe() {
      this.callback([{ contentRect: { width, height } } as ResizeObserverEntry], this as unknown as ResizeObserver)
    }
    disconnect() {}
  })
  try {
    const point = (i: number) => ({ latitude: 57, longitude: 11 + i / 1000 })
    const drive: Journey = {
      locations: [point(0), point(end)], zone_data_stale: false,
      legs: [
        { shape: [0, 1, 2, 4].map(point), warned: true, marked: [{ kind: 'way', osm_type: 'w', osm_id: '1', from: 1, to: 2 }] },
        { shape: [4, end === 10 ? 5 : 6, end].map(point), warned: false },
      ],
    }
    const stop = point(position)
    const zone = { id: 1, name: 'Park', ...stop, stop }
    render(<RouteMap journey={drive} zones={[zone]} active={focused ? 0 : undefined} />)
    const pin = screen.getByRole('button', { name: 'Zone 1, Park' })
    const [x, y] = points('Leg 2').at(-1)!
    expect(x! + 10).toBeLessThanOrEqual(width - 52)
    expect(Math.hypot(parseFloat(pin.style.left) - x!, parseFloat(pin.style.top) - y!)).toBeGreaterThanOrEqual(32)
    const startX = points('Leg 1')[0]![0]!
    if (width === 320) expect(startX).toBeGreaterThan(10)
    else expect(startX).toBeLessThan(0) // The other end can already be outside the focused view.
    expect(x! - startX).toBeGreaterThanOrEqual(focused && end === 8 ? 200 : 195)
    expect(points('Private stretch 1')).toEqual(points('Leg 1').slice(1, 3))
    expect(screen.getByText('End')).toBeTruthy()
  } finally {
    vi.unstubAllGlobals()
  }
})

test.each([1, 7, 24])('protected crossing stays clear of %i zone badges on a narrow phone', count => {
  vi.stubGlobal('ResizeObserver', class {
    constructor(private callback: ResizeObserverCallback) {}
    observe() {
      this.callback([{ contentRect: { width: 320, height: 176 } } as ResizeObserverEntry], this as unknown as ResizeObserver)
    }
    disconnect() {}
  })
  try {
    const point = (i: number) => ({ latitude: 57, longitude: 11 + i / 1000 })
    const drive: Journey = {
      locations: [point(0), point(8)], zone_data_stale: false,
      legs: [
        { shape: [0, 4.4, 4.8, 6].map(point), warned: true, marked: [{ kind: 'way', osm_type: 'w', osm_id: '1', from: 1, to: 2 }] },
        { shape: [6, 8].map(point), warned: false },
      ],
    }
    const zones = Array.from({ length: count }, (_, i) => ({ id: i + 1, name: 'Park', ...point(6), stop: point(6) }))
    render(<RouteMap journey={drive} zones={zones} />)
    const [a, b] = points('Private stretch 1')
    const badges = screen.getAllByRole('button', { name: /^Zone \d+, Park/ })
    expect(badges).toHaveLength(count)
    const placed = badges.filter(pin => pin.style.left)
    expect(placed.length).toBeGreaterThan(0)
    if (count === 7) expect(placed).toHaveLength(7)
    if (count === 24) expect(placed.length).toBeLessThan(24)
    for (const pin of placed) {
      const x = parseFloat(pin.style.left)
      const y = parseFloat(pin.style.top)
      const dx = Math.max(0, a![0]! - x, x - b![0]!)
      expect(Math.hypot(dx, y - a![1]!)).toBeGreaterThan(24)
    }
  } finally {
    vi.unstubAllGlobals()
  }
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

test('Fit route follows panel and rotation resizes until manual movement or a new zone focus', () => {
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
  try {
    const point = (latitude: number) => ({ longitude: 12, latitude })
    const shape = [point(60), point(60.1)]
    const drive = { ...journey, locations: shape, legs: [{ shape, warned: false }] }
    const zones = [60.005, 60.095].map((latitude, id) => ({
      id, name: String(id), ...point(latitude), stop: point(latitude),
    }))
    const { rerender } = render(<RouteMap journey={drive} zones={zones} active={0} />)
    resize!(360, 500)
    press('Fit route')
    for (const [width, height] of [[360, 224], [500, 174], [320, 480]] as const) {
      resize!(width, height)
      for (const pin of screen.getAllByRole('button', { name: /^Zone / })) {
        expect(parseFloat(pin.style.top)).toBeGreaterThanOrEqual(22)
        expect(parseFloat(pin.style.top)).toBeLessThanOrEqual(height - 22)
      }
      for (const [x, y] of points('Leg 1')) {
        expect(x).toBeCloseTo(width / 2)
        expect(y).toBeGreaterThan(0)
        expect(y).toBeLessThan(height)
      }
    }
    expect(screen.getByLabelText('Zone 1, 0').getAttribute('aria-pressed')).toBe('true')
    press('Zoom in')
    fireEvent.keyDown(screen.getByRole('img', { name: /Driving route/ }), { key: 'ArrowRight' })
    const moved = points('Leg 1')
    resize!(360, 224)
    expect(points('Leg 1')).toEqual(moved.map(([x, y]) => [expect.closeTo(x! + 20), expect.closeTo(y! - 128)]))
    press('Fit route')
    rerender(<RouteMap journey={drive} zones={zones} active={1} />)
    expect(points('Leg 1')[0]![1]).toBeGreaterThan(224)
    const first = screen.getByRole('button', { name: 'Zone 1, 0' })
    act(() => first.focus())
    expect(document.activeElement).toBe(first)
    const anchor = screen.getByRole('img', { name: /Driving route/ }).querySelector('circle[data-zone-id="0"]')!
    expect(Number(anchor.getAttribute('cy'))).toBeCloseTo(112)
    expect(parseFloat(first.style.top)).toBeGreaterThanOrEqual(22)
    expect(parseFloat(first.style.top)).toBeLessThanOrEqual(202)
  } finally {
    vi.unstubAllGlobals()
  }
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

test('lays out the full selected crossing caption beside the key and resets it with the picker', () => {
  render(<RouteMap journey={{ ...journey, legs: [{
    shape: [start, { ...start, latitude: 60.001 }, { ...via, latitude: 60.002 }, via],
    warned: true, marked: [
      { kind: 'way', osm_type: 'w', osm_id: '1', from: 1, to: 2 },
      { kind: 'way', osm_type: 'w', osm_id: '2', from: 0, to: 3 },
    ],
  }, journey.legs[1]!] }} />)
  const picker = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Jump to a private crossing' })
  for (const value of ['0', '1', '']) {
    fireEvent.change(picker, { target: { value } })
    const caption = picker.parentElement!.querySelector('span[aria-hidden="true"]')
    expect(caption?.textContent).toBe(picker.selectedOptions[0]!.text)
    expect(caption?.classList.contains('whitespace-normal')).toBe(true)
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
