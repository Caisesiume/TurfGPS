import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import RouteMap from './RouteMap'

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
