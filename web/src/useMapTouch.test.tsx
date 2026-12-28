import { cleanup, fireEvent, render } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, expect, test, vi } from 'vitest'
import useMapTouch from './useMapTouch'

afterEach(cleanup)

function setup(scale = 2, minScale = 1) {
  const moved = vi.fn()
  function MapSurface({ height = 200 }) {
    const [view, setView] = useState({ x: 10, y: 20, scale })
    const handlers = useMapTouch(view, { width: 320, height }, minScale, next => {
      moved(next)
      setView(next)
    })
    return <svg role="img" {...handlers} />
  }
  const { getByRole, rerender } = render(<MapSurface />)
  const map = getByRole('img')
  const capture = vi.fn()
  Object.assign(map, { setPointerCapture: capture, getBoundingClientRect: () => ({ width: 640 }) })
  return { map, moved, capture, resize: () => rerender(<MapSurface height={300} />) }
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
