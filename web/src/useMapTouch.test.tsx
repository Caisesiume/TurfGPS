import { cleanup, fireEvent, render } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, expect, test, vi } from 'vitest'
import useMapTouch from './useMapTouch'

afterEach(cleanup)

function setup(scale = 2, minScale = 1) {
  const moved = vi.fn()
  const tapped = vi.fn()
  const clicked = vi.fn()
  function MapSurface({ height = 200, picking = true, marker = false }) {
    const [view, setView] = useState({ x: 10, y: 20, scale })
    const handlers = useMapTouch(view, { width: 320, height }, minScale, next => {
      moved(next)
      setView(next)
    }, picking ? point => tapped(point) : undefined)
    return <div>
      <svg role="img" {...handlers} />
      {marker && <button {...handlers} onClick={clicked}>Your stop</button>}
    </div>
  }
  const { getByRole, rerender } = render(<MapSurface />)
  const map = getByRole('img')
  const capture = vi.fn()
  Object.assign(map, { setPointerCapture: capture, getBoundingClientRect: () => ({ width: 640 }) })
  return {
    map, moved, tapped, clicked, capture,
    resize: () => rerender(<MapSurface height={300} />),
    mode: (picking: boolean, marker = false) => rerender(<MapSurface picking={picking} marker={marker} />),
    marker: () => getByRole('button'),
  }
}

test('mouse drags use the displayed width and stop on lost capture', () => {
  const { map, moved, capture } = setup()
  const mouse = { pointerType: 'mouse', pointerId: 3, clientX: 100, clientY: 100 }
  fireEvent.pointerDown(map, { ...mouse, button: 2 })
  expect(capture).not.toHaveBeenCalled()
  fireEvent.pointerDown(map, { ...mouse, button: 0 })
  expect(capture).toHaveBeenCalledWith(3)
  fireEvent.pointerMove(map, { ...mouse, clientX: 120, clientY: 80 })
  expect(moved).toHaveBeenLastCalledWith({ x: 5, y: 25, scale: 2 })
  fireEvent.lostPointerCapture(map, mouse)
  fireEvent.pointerMove(map, mouse)
  expect(moved).toHaveBeenCalledTimes(1)
})

const first = { pointerType: 'touch', pointerId: 1, clientX: 180, clientY: 140 }
const second = { ...first, pointerId: 2, clientX: 340 }

test('panning a captured stop out of view leaves the next marker clickable', () => {
  const { map, moved, clicked, mode, marker } = setup()
  mode(false, true)
  const stop = marker()
  const capture = vi.fn()
  Object.assign(stop, { setPointerCapture: capture })
  fireEvent.pointerDown(stop, first)
  expect(capture).toHaveBeenCalledWith(first.pointerId)
  fireEvent.pointerMove(stop, { ...first, clientX: 240 })
  mode(false)
  expect(stop.isConnected).toBe(false)
  // The removed button cannot deliver lostpointercapture to React.
  fireEvent.pointerMove(map, first)
  expect(moved).toHaveBeenCalledTimes(1)
  mode(false, true)
  fireEvent.pointerDown(marker(), second)
  fireEvent.pointerUp(marker(), second)
  fireEvent.click(marker(), { detail: 1 })
  expect(clicked).toHaveBeenCalledOnce()
})

test('removing a marker during a pinch leaves the other finger free to pan', () => {
  const { map, moved, mode, marker } = setup()
  mode(true, true)
  fireEvent.pointerDown(marker(), first)
  fireEvent.pointerDown(map, second)
  mode(true)
  fireEvent.pointerMove(map, { ...second, clientX: 380 })
  expect(moved).toHaveBeenLastCalledWith({ x: 0, y: 20, scale: 2 })
})

test('leaving and re-entering placement cancels a held tap but permits the next one', () => {
  const { map, tapped, mode } = setup()
  fireEvent.pointerDown(map, first)
  mode(false)
  mode(true)
  fireEvent.pointerUp(map, first)
  expect(tapped).not.toHaveBeenCalled()
  fireEvent.pointerDown(map, second)
  mode(true)
  fireEvent.pointerUp(map, second)
  expect(tapped).toHaveBeenCalledOnce()
})

test('changing mode blocks a held marker click but preserves keyboard activation', () => {
  const { clicked, mode, marker } = setup()
  mode(false, true)
  fireEvent.pointerDown(marker(), first)
  mode(true, true)
  fireEvent.pointerUp(marker(), first)
  fireEvent.click(marker(), { detail: 1 })
  expect(clicked).not.toHaveBeenCalled()
  fireEvent.click(marker(), { detail: 0 })
  expect(clicked).toHaveBeenCalledOnce()
})

test('only an uninterrupted tap picks, even if a drag returns to its origin', () => {
  const { map, tapped } = setup()
  fireEvent.pointerDown(map, first)
  fireEvent.pointerMove(map, { ...first, clientX: 220 })
  fireEvent.pointerMove(map, first)
  fireEvent.pointerUp(map, first)
  fireEvent.pointerDown(map, first)
  fireEvent.pointerDown(map, second)
  fireEvent.pointerUp(map, second)
  fireEvent.pointerUp(map, first)
  fireEvent.pointerDown(map, first)
  fireEvent.pointerCancel(map, first)
  fireEvent.pointerUp(map, first)
  expect(tapped).not.toHaveBeenCalled()
  fireEvent.pointerDown(map, first)
  fireEvent.pointerUp(map, first)
  expect(tapped).toHaveBeenCalledWith({ x: -25, y: 5 })
})

test('pinch follows the moving midpoint, then continues as a drag until cancellation', () => {
  const { map, moved } = setup()
  Object.assign(map, { getBoundingClientRect: () => ({ left: 20, top: 40, width: 640, height: 400 }) })
  fireEvent.pointerDown(map, first)
  fireEvent.pointerDown(map, second)
  fireEvent.pointerMove(map, { ...second, clientX: 500 })
  expect(moved).toHaveBeenLastCalledWith({ x: -10, y: 7.5, scale: 4 })
  fireEvent.pointerUp(map, second)
  fireEvent.pointerMove(map, { ...first, clientY: 180 })
  expect(moved).toHaveBeenLastCalledWith({ x: -10, y: 2.5, scale: 4 })
  fireEvent.pointerCancel(map, first)
  fireEvent.pointerMove(map, first)
  expect(moved).toHaveBeenCalledTimes(2)
})

test.each([[2, 1, 200, 1], [15000, 1, 500, 20000], [25000, 25000, 500, 25000]])(
  'bounds pinch from %i at minimum %i', (scale, min, clientX, expected) => {
    const { map, moved } = setup(scale, min)
    fireEvent.pointerDown(map, first)
    fireEvent.pointerDown(map, second)
    fireEvent.pointerMove(map, { ...second, clientX })
    expect(moved).toHaveBeenLastCalledWith(expect.objectContaining({ scale: expected }))
  },
)

test('resize discards both contacts and allows a fresh drag', () => {
  const { map, moved, resize } = setup()
  fireEvent.pointerDown(map, first)
  fireEvent.pointerDown(map, second)
  resize()
  fireEvent.pointerMove(map, first)
  expect(moved).not.toHaveBeenCalled()
  fireEvent.pointerDown(map, second)
  fireEvent.pointerMove(map, { ...second, clientX: 380 })
  expect(moved).toHaveBeenLastCalledWith({ x: 0, y: 20, scale: 2 })
})
