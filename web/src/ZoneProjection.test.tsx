import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import type { Point } from './journey'
import RouteMap from './RouteMap'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

function drive(...shape: Point[]) {
  return { locations: shape, legs: [{ shape, warned: false }], zone_data_stale: false }
}

// Historical 2026-08-03 controls from swarm.plan, with synthetic car positions.
// Fractional XYZ columns and rows evaluated independently at z18 using
// 2^18 (lon + 180)/360 and 2^17 (1 - ln(tan(pi/4 + latRadians/2))/pi).
const basar = {
  id: 372, name: 'BasarZone', latitude: 57.702533, longitude: 11.969041,
  stop: { latitude: 57.7022, longitude: 11.9685 },
}
const opera = {
  id: 11452, name: 'GothOpera', latitude: 57.711322, longitude: 11.964261,
  stop: { latitude: 57.711, longitude: 11.964 },
}
const basarXYZ = [139787.5896775111, 79362.1999678374] as const
const operaXYZ = [139784.1089877333, 79350.22064585773] as const
const city = drive({ latitude: 57.707, longitude: 11.947 }, { latitude: 57.707, longitude: 11.987 })

function setup(maxZoom?: number) {
  vi.useFakeTimers()
  vi.stubEnv('VITE_LOCAL_MAP_TILES', String(maxZoom !== undefined))
  // Retain the requested XYZ identity through the same-origin blob conversion.
  const paths = new WeakMap<Blob, string>()
  vi.stubGlobal('fetch', vi.fn(async (path: string) => {
    if (Number(path.split('/')[2]) > (maxZoom ?? -1)) return new Response(null, { status: 404 })
    const blob = new Blob([], { type: 'image/png' })
    paths.set(blob, path)
    return { ok: true, blob: async () => blob }
  }))
  vi.stubGlobal('URL', class extends URL {
    static createObjectURL = (blob: Blob) => 'blob:' + paths.get(blob)
    static revokeObjectURL = vi.fn()
  })
  let resize: (width: number, height: number) => void
  vi.stubGlobal('ResizeObserver', class {
    constructor(callback: (entries: { contentRect: { width: number, height: number } }[]) => void) {
      resize = (width, height) => callback([{ contentRect: { width, height } }])
    }
    observe() {}
    disconnect() {}
  })
  return (width: number, height: number) => {
    act(() => resize(width, height))
    expect(map().getAttribute('viewBox')).toBe('0 0 ' + width + ' ' + height)
  }
}

const map = () => screen.getByRole('img', { name: /Driving route/ })
const click = (name: string) => fireEvent.click(screen.getByLabelText(name))
const loadTiles = () => act(async () => { await vi.advanceTimersByTimeAsync(100) })

function anchor(id: number) {
  return map().querySelector('circle[data-zone-id="' + id + '"]')!
}

function checkAnchor(id: number, x: number, y: number) {
  const dot = anchor(id)
  expect(dot).toBeTruthy()
  expect(dot.closest('[transform], [display="none"], [visibility="hidden"], [opacity="0"]')).toBeNull()
  expect(Number(dot.getAttribute('r'))).toBeGreaterThan(0)
  const [, , width, height] = map().getAttribute('viewBox')!.split(' ').map(Number)
  const cx = Number(dot.getAttribute('cx'))
  const cy = Number(dot.getAttribute('cy'))
  expect(cx > 0 && cx < width! && cy > 0 && cy < height!).toBe(true)
  const dx = cx - x
  const dy = cy - y
  expect(Math.hypot(dx, dy), 'zone ' + id + ' error in CSS pixels').toBeLessThanOrEqual(1)
}

function checkTile(id: number, [column, row]: readonly [number, number], zoom: number) {
  const x = column / 2 ** (18 - zoom)
  const y = row / 2 ** (18 - zoom)
  const path = 'blob:/tiles/' + zoom + '/' + Math.floor(x) + '/' + Math.floor(y) + '.png'
  const tile = map().querySelector('image[href="' + path + '"]')
  expect(tile, path).toBeTruthy()
  expect(tile!.closest('[transform]')).toBeNull()
  const attr = (name: string) => Number(tile!.getAttribute(name))
  checkAnchor(id, attr('x') + (x % 1) * attr('width'), attr('y') + (y % 1) * attr('height'))
}

test('Göteborg anchors track XYZ through pan, zoom, device rotation, resize and focus', async () => {
  const resize = setup(18)
  const zones = [basar, opera]
  const { rerender } = render(<RouteMap journey={city} zones={zones} />)
  resize(390, 740)
  await loadTiles()
  checkTile(basar.id, basarXYZ, 13)
  checkTile(opera.id, operaXYZ, 13)
  const before = Number(anchor(basar.id).getAttribute('cx'))
  fireEvent.keyDown(map(), { key: 'ArrowRight' })
  expect(Number(anchor(basar.id).getAttribute('cx'))).toBeCloseTo(before - 36)
  await loadTiles()
  checkTile(basar.id, basarXYZ, 13)
  click('Zoom in')
  await loadTiles()
  checkTile(opera.id, operaXYZ, 14)
  resize(740, 390)
  await loadTiles()
  checkTile(basar.id, basarXYZ, 14)
  resize(420, 600)
  await loadTiles()
  checkTile(opera.id, operaXYZ, 14)
  rerender(<RouteMap journey={city} zones={zones} active={0} />)
  await loadTiles()
  checkTile(basar.id, basarXYZ, 17)
  // Negative control: shifting only the painted anchor must trip the same oracle.
  const dot = anchor(basar.id)
  dot.setAttribute('cx', String(Number(dot.getAttribute('cx')) + 2))
  expect(() => checkTile(basar.id, basarXYZ, 17)).toThrow(/error in CSS pixels/)
})

test('a focused target stays aligned with its z16 ancestor when z18 and z17 are missing', async () => {
  const resize = setup(16)
  render(<RouteMap journey={city} zones={[opera]} active={0} />)
  resize(390, 740)
  click('Zoom in')
  await loadTiles()
  await loadTiles()
  await loadTiles()
  expect(fetch).toHaveBeenCalledWith('/tiles/18/139784/79350.png', expect.anything())
  expect(fetch).toHaveBeenCalledWith('/tiles/17/69892/39675.png', expect.anything())
  checkTile(opera.id, operaXYZ, 16)
})

test('an eastern crossing of the date line uses the wrapped XYZ column', async () => {
  const resize = setup(18)
  const stop = { latitude: 12, longitude: 179.999 }
  const zone = { id: 1, name: 'Across', latitude: 12.001, longitude: -179.997, stop }
  const journey = drive({ latitude: 12, longitude: 179.98 }, { latitude: 12, longitude: -179.98 })
  render(<RouteMap journey={journey} zones={[zone]} />)
  resize(390, 740)
  await loadTiles()
  checkTile(zone.id, [2.184533333323068, 122268.52971048553], 13)
})

test('plain map scales longitude at 60° and keeps north up without tiles', async () => {
  const resize = setup()
  const journey = drive({ latitude: 60, longitude: 10 }, { latitude: 60, longitude: 18 })
  const zone = { id: 1, name: 'North', latitude: 60.5, longitude: 15, stop: { latitude: 60, longitude: 15 } }
  render(<RouteMap journey={journey} zones={[zone]} />)
  // 400 px between the two 62 px margins. Eight degrees east at 60°
  // span four degrees north. Target is 1/8 width east and 1/16 above centre.
  resize(524, 680)
  checkAnchor(zone.id, 312, 315)
  fireEvent.keyDown(map(), { key: 'ArrowDown' })
  checkAnchor(zone.id, 312, 279)
  click('Zoom in')
  checkAnchor(zone.id, 362, 218)
  resize(680, 524)
  checkAnchor(zone.id, 440, 140)
  click('Fit route')
  checkAnchor(zone.id, 409.5, 227.25)
  await loadTiles()
  expect(fetch).not.toHaveBeenCalled()
  expect(map().querySelector('image')).toBeNull()
})
