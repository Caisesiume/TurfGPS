import { cleanup, fireEvent, render, waitFor } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import MapTiles from './MapTiles'

const view = { centerX: 0, centerY: 0, scale: 1024, width: 320, height: 480 }
function layer(props = view) {
  return <svg><MapTiles {...props} /></svg>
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
