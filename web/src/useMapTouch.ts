import { useLayoutEffect, useRef, type MouseEvent, type PointerEvent } from 'react'

type Point = { x: number; y: number }
type View = Point & { scale: number }
type Size = { width: number; height: number }
type MapPointer = PointerEvent<SVGSVGElement | HTMLButtonElement>
type Contact = Point & { target: Element }

function measure(points: Map<number, Contact>) {
  const [a, b = a] = points.values()
  if (!a || !b) throw new Error('Cannot measure an empty gesture')
  return {
    x: (a.x + b.x) / 2,
    y: (a.y + b.y) / 2,
    distance: Math.hypot(a.x - b.x, a.y - b.y),
  }
}

export default function useMapTouch(view: View, size: Size, minScale: number, onMove: (view: View) => void,
  onTap?: (point: Point) => void) {
  const contacts = useRef(new Map<number, Contact>())
  const picking = Boolean(onTap)
  const tap = useRef<Point | null>(null)
  const blockClick = useRef(false)
  const camera = useRef(view)
  useLayoutEffect(() => { camera.current = view }, [view])
  useLayoutEffect(() => {
    if (contacts.current.size) blockClick.current = true
    contacts.current.clear()
    tap.current = null
  }, [size.width, size.height, picking])

  // Panning can unmount a marker before React receives lostpointercapture.
  useLayoutEffect(() => {
    for (const [id, contact] of contacts.current) {
      if (contact.target.isConnected) continue
      contacts.current.delete(id)
      tap.current = null
      blockClick.current = true
    }
  })

  function position(event: MapPointer) {
    const target = event.currentTarget
    const surface = target instanceof HTMLButtonElement ? target.parentElement! : target
    const rect = surface.getBoundingClientRect()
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
    blockClick.current = contacts.current.size > 0
    const canTap = onTap || event.currentTarget instanceof HTMLButtonElement
    tap.current = !blockClick.current && canTap ? { x: event.clientX, y: event.clientY } : null
    event.currentTarget.setPointerCapture?.(event.pointerId)
    contacts.current.set(event.pointerId, { ...position(event), target: event.currentTarget })
  }

  function stillTap(event: MapPointer) {
    const start = tap.current
    if (!start) return false
    if (Math.hypot(event.clientX - start.x, event.clientY - start.y) <= 5) return true
    tap.current = null
    blockClick.current = true
    return false
  }

  function onPointerMove(event: MapPointer) {
    const points = contacts.current
    const contact = points.get(event.pointerId)
    if (!contact) return
    if (stillTap(event)) return
    const before = measure(points)
    Object.assign(contact, position(event))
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
    if (!contacts.current.delete(event.pointerId)) return
    if (event.type !== 'pointerup') blockClick.current = true
    if (!blockClick.current && stillTap(event) && event.currentTarget instanceof SVGSVGElement) {
      const offset = position(event)
      const from = camera.current
      onTap?.({ x: from.x + offset.x / from.scale, y: from.y + offset.y / from.scale })
    }
    tap.current = null
  }

  // Pointer capture can dispatch a click on the original marker even after a pan.
  function onClickCapture(event: MouseEvent) {
    if (event.detail && blockClick.current) event.stopPropagation()
  }

  return { onPointerDown, onPointerMove, onPointerUp: finish, onPointerCancel: finish, onLostPointerCapture: finish, onClickCapture }
}
