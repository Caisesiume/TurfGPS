import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import type { Journey } from './journey'
import RouteMap from './RouteMap'

afterEach(cleanup)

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

function press(name: string) {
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
  press('1 · Stretch · Leg 1 · From Start')
  const detail = points('Private stretch 1')
  expect(detail[1]![0]! - detail[0]![0]!).toBeGreaterThan(100)
  press('2 · Gate · Leg 1 · At Start')
  expect(points('Leg 1')[0]).toEqual([160, 140])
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

test('keeps a vertical private approach clear of the end label and uses the supplied barrier point', () => {
  const at = { ...end, latitude: 60.005 }
  render(<RouteMap journey={{ locations: [via, end], zone_data_stale: false, legs: [
    { shape: [via, at, end], warned: true, marked: [
      { kind: 'way', osm_type: 'w', osm_id: '4', from: 0, to: 2 },
      { kind: 'barrier', osm_type: 'n', osm_id: '5', from: 0, to: 1, at },
    ] },
  ] }} />)
  expect(points('Private stretch 1')).toEqual(points('Leg 1'))
  expect(screen.getByLabelText('Private gate 2').getAttribute('transform')).toBe('translate(' + points('Leg 1')[1]!.join(',') + ')')
  expect(screen.getByText('End').parentElement!.getAttribute('transform')).not.toBe('translate(160,94)')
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
    expect(screen.getByRole('button', { name }).textContent).toBe(name)
  }
})

test('reveals the map on selection without moving keyboard focus', () => {
  render(<RouteMap journey={journey} />)
  const map = screen.getByRole('img', { name: /Driving route/ })
  const scrollIntoView = vi.fn()
  Object.assign(map, { scrollIntoView })
  const button = screen.getByRole('button', { name: /2 · Gate/ })
  button.focus()
  fireEvent.click(button)
  expect(scrollIntoView).toHaveBeenCalledWith({ block: 'nearest' })
  expect(document.activeElement).toBe(button)
})
