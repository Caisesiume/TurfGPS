import { useLayoutEffect, useRef, type PointerEvent } from 'react'

type Point = { x: number; y: number }
type View = Point & { scale: number }
type Size = { width: number; height: number }
type MapPointer = PointerEvent<SVGSVGElement>

function measure(points: Map<number, Point>) {
  const [a, b = a] = points.values()
  if (!a || !b) throw new Error('Cannot measure an empty gesture')
  return {
    x: (a.x + b.x) / 2,
    y: (a.y + b.y) / 2,
    distance: Math.hypot(a.x - b.x, a.y - b.y),
  }
}

export default function useMapTouch(view: View, size: Size, minScale: number, onMove: (view: View) => void) {
  const contacts = useRef(new Map<number, Point>())
  const camera = useRef(view)
  useLayoutEffect(() => { camera.current = view }, [view])
  useLayoutEffect(() => { contacts.current.clear() }, [size.width, size.height])

  function position(event: MapPointer) {
    const rect = event.currentTarget.getBoundingClientRect()
    const width = rect.width || size.width
    const height = rect.height || width * size.height / size.width
    // SVG's default viewBox alignment centers the drawing with uniform scaling.
    const ratio = Math.max(size.width / width, size.height / height)
    return {
      x: (event.clientX - (rect.left || 0) - width / 2) * ratio,
      y: (event.clientY - (rect.top || 0) - height / 2) * ratio,
    }
  }

  function onPointerDown(event: MapPointer) {
    if (event.button !== 0 || contacts.current.size >= 2) return
    event.currentTarget.setPointerCapture?.(event.pointerId)
    contacts.current.set(event.pointerId, position(event))
  }

  function onPointerMove(event: MapPointer) {
    const points = contacts.current
    if (!points.has(event.pointerId)) return
    const before = measure(points)
    points.set(event.pointerId, position(event))
    const after = measure(points)
    const from = camera.current
    const factor = before.distance ? after.distance / before.distance : 1
    const scale = Math.max(minScale, Math.min(Math.max(minScale, 20000), from.scale * factor))
    // Keep the map point under the old midpoint under the new one, even at a zoom limit.
    const next = scale === from.scale ? {
      x: from.x + (before.x - after.x) / scale,
      y: from.y + (before.y - after.y) / scale,
      scale,
    } : {
      x: from.x + before.x / from.scale - after.x / scale,
      y: from.y + before.y / from.scale - after.y / scale,
      scale,
    }
    camera.current = next
    onMove(next)
  }

  function finish(event: MapPointer) {
    contacts.current.delete(event.pointerId)
  }

  return { onPointerDown, onPointerMove, onPointerUp: finish, onPointerCancel: finish, onLostPointerCapture: finish }
}
