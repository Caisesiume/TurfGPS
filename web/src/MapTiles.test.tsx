import { useState } from 'react'
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import MapTiles from './MapTiles'
import RouteMap from './RouteMap'

const view = { centerX: 0, centerY: 0, scale: 1024, width: 320, height: 480 }
function layer(props = view) {
  return <Layer {...props} />
}
function Layer(props: typeof view) {
  const [notice, setNotice] = useState('')
  return <><svg><MapTiles {...props} onNotice={setNotice} /></svg><span>{notice}</span></>
}

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

test.each([undefined, 'false', 'TRUE'])('only exact opt-in requests tiles (%s)', flag => {
  vi.useFakeTimers()
  vi.stubEnv('VITE_LOCAL_MAP_TILES', flag)
  const request = vi.fn()
  vi.stubGlobal('fetch', request)
  const { container } = render(layer())
  expect(container.querySelector('rect')).toBeTruthy()
  expect(container.querySelector('image')).toBeNull()
  vi.runAllTimers()
  expect(request).not.toHaveBeenCalled()
  expect(screen.queryByText(/Map incomplete|Map unavailable/)).toBeNull()
})

test('wraps longitude, clips latitude and renders only local PNG blobs', async () => {
  vi.stubEnv('VITE_LOCAL_MAP_TILES', 'true')
  const request = vi.fn(async (path: string, init: RequestInit) => {
    if (init.redirect !== 'error') throw Error()
    return path.endsWith('/3/0.png') ? new Response('tile', { headers: { 'Content-Type': 'image/png' } }) : new Response('html')
  })
  vi.stubGlobal('fetch', request)
  const revoke = vi.fn()
  vi.stubGlobal('URL', class extends URL {
    static createObjectURL = () => 'blob:tile'
    static revokeObjectURL = revoke
  })
  const { container, unmount } = render(layer({ ...view, centerX: -1 }))
  const image = await waitFor(() => {
    const tile = container.querySelector('image')
    expect(tile).toBeTruthy()
    return tile!
  })
  expect(request.mock.calls.map(([url]) => url).sort()).toEqual(['/tiles/2/0/0.png', '/tiles/2/3/0.png'])
  for (const [, init] of request.mock.calls) {
    expect(init).toMatchObject({ mode: 'same-origin', redirect: 'error', referrerPolicy: 'no-referrer', credentials: 'omit' })
  }
  expect(image.getAttribute('href')).toBe('blob:tile')
  expect(image.getAttribute('x')).toBe('-96')
  expect(image.getAttribute('y')).toBe('240')
  fireEvent.error(image)
  expect(container.querySelector('image')).toBeNull()
  unmount()
  expect(revoke).toHaveBeenCalledWith('blob:tile')
})

test('bounds zoom and visible requests, cancels stale work and tolerates failure', async () => {
  vi.stubEnv('VITE_LOCAL_MAP_TILES', 'true')
  const request = vi.fn<(path: string, init: RequestInit) => Promise<Response>>().mockRejectedValue(Error())
  vi.stubGlobal('fetch', request)
  const { container, rerender } = render(layer({ ...view, scale: 2 ** 32 }))
  await waitFor(() => expect(request).toHaveBeenCalled())
  expect(request.mock.calls[0]![0]).toMatch(/^\/tiles\/18\//)
  rerender(layer({ ...view, width: 4096, height: 4096, centerY: 0.5, scale: 65536 }))
  expect(request.mock.calls[0]![1].signal?.aborted).toBe(true)
  await waitFor(() => expect(request.mock.calls.length).toBeGreaterThan(2))
  expect(request.mock.calls.length).toBeLessThanOrEqual(34)
  expect(container.querySelector('image')).toBeNull()
})

// Fractions of one Göteborg XYZ tile. The stop is on the road and the zone
// is nearby, with a much longer route so selection changes the camera.
function quay(x: number, y: number) {
  return {
    longitude: (34947 + x) / 65536 * 360 - 180,
    latitude: Math.atan(Math.sinh(Math.PI * (1 - 2 * (19841 + y) / 65536))) * 180 / Math.PI,
  }
}

function localTiles(maxZoom: number) {
  vi.stubEnv('VITE_LOCAL_MAP_TILES', 'true')
  const sources = new WeakMap<Blob, string>()
  vi.stubGlobal('URL', class extends URL {
    static createObjectURL = (blob: Blob) => 'blob:' + sources.get(blob)
    static revokeObjectURL = vi.fn()
  })
  const request = vi.fn(async (path: string, init: RequestInit) => {
    const z = Number(path.split('/')[2])
    if (z < 13 || z > maxZoom || init.signal?.aborted) return new Response(null, { status: 404 })
    const blob = new Blob([path], { type: 'image/png' })
    sources.set(blob, path)
    return { ok: true, blob: async () => blob }
  })
  vi.stubGlobal('fetch', request)
  return request
}

test.each([17, 18])('keeps the preview tile aligned with the selected zone and road at zoom %i', async zoom => {
  const request = localTiles(16)
  const stop = quay(0.4, 0.55)
  const locations = [quay(-1, 0.55), quay(2, 0.55)]
  const journey = { locations, legs: [{ shape: [locations[0]!, stop, locations[1]!], warned: false }], zone_data_stale: false }
  const zone = { id: 1, name: 'Quay', ...quay(0.6, 0.45), stop }
  const pick = vi.fn()
  render(<RouteMap journey={journey} zones={[zone]} active={0} onPick={pick} />)
  if (zoom === 18) fireEvent.click(screen.getByLabelText('Zoom in'))
  const map = screen.getByRole('img', { name: /Driving route/ })
  const tile = await waitFor(() => {
    const image = map.querySelector('image[href="blob:/tiles/16/34947/19841.png"]')
    expect(image).toBeTruthy()
    return image!
  })
  for (const image of map.querySelectorAll('image')) fireEvent.load(image)
  expect(screen.getByRole('status').textContent).toBe('')
  expect(screen.getByRole('link', { name: /OpenStreetMap/ })).toBeTruthy()
  const paths = request.mock.calls.map(([url]) => url)
  expect(paths).toContainEqual(expect.stringMatching('^/tiles/' + zoom + '/'))
  expect(paths.length).toBeLessThanOrEqual(32)
  for (const [path, init] of request.mock.calls) {
    expect(path).toMatch(/^\/tiles\/1[3-8]\/\d+\/\d+\.png$/)
    expect(init).toMatchObject({ mode: 'same-origin', redirect: 'error', referrerPolicy: 'no-referrer', credentials: 'omit' })
  }

  const size = Number(tile.getAttribute('width'))
  const x = (fraction: number) => Number(tile.getAttribute('x')) + size * fraction
  const y = (fraction: number) => Number(tile.getAttribute('y')) + size * fraction
  const anchor = map.querySelector('line + circle[r="3"]')!
  expect(Number(anchor.getAttribute('cx'))).toBeCloseTo(x(0.6))
  expect(Number(anchor.getAttribute('cy'))).toBeCloseTo(y(0.45))
  const road = screen.getByLabelText('Leg 1')
  expect(tile.compareDocumentPosition(road) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  const [sx, sy] = road.getAttribute('points')!.split(' ')[1]!.split(',').map(Number)
  expect(sx).toBeCloseTo(x(0.4))
  expect(sy).toBeCloseTo(y(0.55))
  const tap = { pointerId: 1, clientX: x(0.4), clientY: y(0.55) }
  fireEvent.pointerDown(map, tap)
  fireEvent.pointerUp(map, tap)
  expect(pick).toHaveBeenCalledWith(stop)
})

test.each([17, 18])('renders native zoom %i detail when available', async zoom => {
  localTiles(zoom)
  const { container } = render(layer({ ...view, centerX: 34947 / 65536, centerY: 19841 / 65536, scale: 256 * 2 ** zoom }))
  const factor = 2 ** (zoom - 16)
  const href = `blob:/tiles/${zoom}/${34947 * factor}/${19841 * factor}.png`
  await waitFor(() => expect(container.querySelector(`image[href="${href}"]`)).toBeTruthy())
})

test('bounds all fallback requests together and cancels them on unmount', async () => {
  const request = localTiles(16)
  // 24 native tiles plus 8 and 4 parents would exceed the 32-request limit.
  const { container, unmount } = render(layer({
    centerX: 34947 / 65536, centerY: 19841 / 65536, scale: 256 * 2 ** 18,
    width: 6 * 256, height: 4 * 256,
  }))
  await waitFor(() => expect(container.querySelectorAll('image[href^="blob:/tiles/16/"]')).toHaveLength(4))
  expect(request.mock.calls.length).toBeLessThanOrEqual(32)
  unmount()
  for (const [, init] of request.mock.calls) expect(init.signal?.aborted).toBe(true)
})

test('reports a one-pixel gap only after load, then clears it on pan', async () => {
  const request = localTiles(16)
  request.mockResolvedValueOnce(new Response(null, { status: 404 }))
  const edge = { centerX: 1 / 65536, centerY: 0.5 + 0.5 / 65536, scale: 256 * 65536, width: 2, height: 2 }
  const { container, rerender } = render(layer(edge))
  const tile = await waitFor(() => {
    expect(container.querySelector('image')).toBeTruthy()
    return container.querySelector('image')!
  })
  expect(screen.queryByText('Map incomplete')).toBeNull()
  fireEvent.load(tile)
  expect(screen.getByText('Map incomplete')).toBeTruthy()
  rerender(layer({ ...edge, centerX: edge.centerX + 1 / edge.scale }))
  expect(screen.queryByText('Map incomplete')).toBeNull()
  fireEvent.error(tile)
  expect(screen.getByText('Map unavailable')).toBeTruthy()
})

test('ignores a stale failure after panning away and back to the same tile', async () => {
  const request = localTiles(16)
  let rejectStale!: (error: Error) => void
  request.mockImplementationOnce(() => new Promise<Response>((_, reject) => { rejectStale = reject }))
  const first = { centerX: 0.5 + 0.5 / 65536, centerY: 0.5 + 0.5 / 65536, scale: 256 * 65536, width: 2, height: 2 }
  const { container, rerender } = render(layer(first))
  await waitFor(() => expect(request).toHaveBeenCalledTimes(1))
  rerender(layer({ ...first, centerX: 0.25 }))
  rerender(layer(first))
  await waitFor(() => expect(container.querySelector('image')).toBeTruthy())
  fireEvent.load(container.querySelector('image')!)
  await act(async () => { rejectStale(Error('offline')) })
  expect(screen.queryByText(/Map incomplete|Map unavailable/)).toBeNull()
})

test('keeps credits and reports unavailable after failed requests and fallback', async () => {
  vi.stubEnv('VITE_LOCAL_MAP_TILES', 'true')
  vi.stubGlobal('fetch', vi.fn().mockRejectedValueOnce(Error('offline'))
    .mockResolvedValue(new Response(null, { status: 503 })))
  const locations = [quay(0.4, 0.55), quay(0.6, 0.45)]
  const journey = { locations, legs: [{ shape: locations, warned: false }], zone_data_stale: false }
  render(<RouteMap journey={journey} />)
  const status = screen.getByRole('status')
  expect(status.textContent).toBe('')
  await waitFor(() => expect(status.textContent).toBe('Map unavailable'))
  expect(screen.getByRole('link', { name: /OpenStreetMap/ })).toBeTruthy()
  expect(screen.getByLabelText('Leg 1')).toBeTruthy()
})
