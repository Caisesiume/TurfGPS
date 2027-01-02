import { useId, useLayoutEffect, useMemo, useRef, useState } from 'react'
import type { Journey, Mark, Point } from './journey'

import type { MapZone } from './StopReview'
import useMapTouch from './useMapTouch'
import MapTiles from './MapTiles'

type Size = { width: number; height: number }
type XY = { x: number; y: number }
type View = XY & { scale: number }

function fit(points: XY[], minimumSpan: number, { width, height }: Size): View {
  let left = Infinity, right = -Infinity, top = Infinity, bottom = -Infinity
  for (const { x, y } of points) {
    left = Math.min(left, x)
    right = Math.max(right, x)
    top = Math.min(top, y)
    bottom = Math.max(bottom, y)
  }
  return {
    x: (left + right) / 2, y: (top + bottom) / 2,
    scale: Math.min(Math.max(1, width - 124) / Math.max(minimumSpan, right - left), Math.max(1, height - 116) / Math.max(minimumSpan, bottom - top)),
  }
}

function crossingLocation(mark: Mark, shape: Point[], start: string, end: string) {
  const last = shape.length - 1
  if (mark.kind === 'barrier') {
    // The indexed segment can touch an endpoint even when the gate does not.
    const at = (p: Point) => p.latitude === mark.at!.latitude && p.longitude === mark.at!.longitude
    if (mark.from === 0 && at(shape[0]!)) return 'At ' + start
    if (mark.to === last && at(shape[last]!)) return 'At ' + end
    // Allow for rounding in the stored and returned six-decimal shape.
    // This affects the description only. Keep the original gate position.
    const near = (p: Point) => {
      const lon = Math.abs(p.longitude - mark.at!.longitude)
      return Math.abs(p.latitude - mark.at!.latitude) <= 2e-6 && Math.min(lon, 360 - lon) <= 2e-6
    }
    if (mark.from === 0 && near(shape[0]!)) return 'Near ' + start
    if (mark.to === last && near(shape[last]!)) return 'Near ' + end
  } else {
    if (mark.from === 0 && mark.to === last) return start + ' to ' + end
    if (mark.from === 0) return 'From ' + start
    if (mark.to === last) return 'To ' + end
  }
  return 'In transit'
}

// Use a wrapped Mercator plane shared with local XYZ tiles. Outside
// tile coverage keep the complete route in an unbounded local plane.
function geometry(journey: Journey, zones: MapZone[], size: Size) {
  const origin = journey.locations[0]!
  const mercator = (lat: number) => 0.5 - Math.asinh(Math.tan(lat * Math.PI / 180)) / (2 * Math.PI)
  const tiled = import.meta.env.VITE_LOCAL_MAP_TILES === 'true' &&
    [...journey.locations, ...zones, ...zones.map(z => z.stop)].every(p => Math.abs(p.latitude) <= 85.051128) &&
    zones.every(z => !z.walk || z.walk.outbound.every(p => Math.abs(p.latitude) <= 85.051128)) &&
    journey.legs.every(l => l.shape.every(p => Math.abs(p.latitude) <= 85.051128) &&
      l.marked?.some(m => m.at && Math.abs(m.at.latitude) > 85.051128) !== true)
  const east = 111195 * Math.max(1e-8, Math.cos(origin.latitude * Math.PI / 180))
  const world = east * 360
  const base = { x: (origin.longitude + 180) / 360, y: mercator(origin.latitude) }
  function project(p: Point, near: number): XY {
    const delta = p.longitude - origin.longitude
    return {
      x: (delta + 360 * Math.round((near / east - delta) / 360)) * east,
      y: tiled ? (mercator(p.latitude) - base.y) * world : (origin.latitude - p.latitude) * 111195,
    }
  }
  let previous = 0
  function unproject({ x, y }: XY): Point {
    const longitude = origin.longitude + x / east
    return {
      longitude: longitude - 360 * Math.floor((longitude + 180) / 360),
      latitude: tiled
        ? Math.atan(Math.sinh(Math.PI * (1 - 2 * (base.y + y / world)))) * 180 / Math.PI
        : origin.latitude - y / 111195,
    }
  }
  const legs = journey.legs.map(leg => leg.shape.map(p => {
    const point = project(p, previous)
    previous = point.x
    return point
  }))
  const placed = new Map(journey.placed_stop_indices?.map((index, ordinal) => [index, ordinal]))
  let via = 0
  const stops = journey.locations.map((p, i) => {
    const ordinal = placed.get(i)
    return {
      ...project(p, legs[i]?.[0]?.x ?? legs[i - 1]?.at(-1)?.x ?? 0),
      ordinal,
      label: ordinal !== undefined ? 'Your stop ' + (ordinal + 1) :
        i === 0 ? 'Start' : i === journey.locations.length - 1 ? 'End' : 'Via ' + ++via,
    }
  })
  const crossings = journey.legs.flatMap((leg, i) => (leg.marked ?? []).map(mark => {
    const shape = legs[i]!
    const gate = mark.kind === 'barrier'
    const path = gate ? [project(mark.at!, shape[mark.from]!.x)] : shape.slice(mark.from, mark.to + 1)
    const location = crossingLocation(mark, leg.shape, stops[i]!.label, stops[i + 1]!.label)
    const segment = gate ? crossingSegment(shape, mark.from, mark.to, path[0]!) : undefined
    return { gate, path, leg: i + 1, location, segment }
  }))
  previous = 0
  const pins = zones.map(zone => {
    const stop = project(zone.stop, previous)
    previous = stop.x
    // The checked return retraces the outbound exactly. Paint it once so
    // reverse dashes cannot fill the gaps. Wrap from this car, never another walk.
    let near = stop.x
    const walk = zone.walk?.outbound.map(p => {
      const point = project(p, near)
      near = point.x
      return point
    })
    return { point: project(zone, near), stop, walk }
  })
  const overview = fit([...legs.flat(), ...stops, ...crossings.flatMap(c => c.path), ...pins.flatMap(p => p.walk ?? [p.point, p.stop])], 12, size)
  // Give the zoom controls a full touch target of clearance without
  // displacing the easternmost zone from its true position.
  if (pins.some(({ point }) => (point.x - overview.x) * overview.scale > size.width / 2 - 74 &&
    (point.y - overview.y) * overview.scale < 175 - size.height / 2)) {
    overview.x += 14 / overview.scale
  }
  return { legs, stops, crossings, pins, overview, tiled, base, world, project, unproject }
}

function PrivateRoadPaint({ id }: { id: string }) {
  return (
    <pattern id={id} width="10" height="10" patternUnits="userSpaceOnUse" patternTransform="rotate(-30)">
      <rect width="10" height="10" fill="#725e89" />
      <rect width="2" height="10" fill="#b9accb" />
    </pattern>
  )
}

// Identify the branch of the road at the gate using only its indexed range.
function crossingSegment(shape: XY[], from: number, to: number, at: XY) {
  let nearest = Infinity
  let segment = from
  for (let i = from; i < to; i++) {
    const a = shape[i]!, b = shape[i + 1]!
    const dx = b.x - a.x, dy = b.y - a.y
    if (!dx && !dy) continue
    const t = Math.max(0, Math.min(1, ((at.x - a.x) * dx + (at.y - a.y) * dy) / (dx * dx + dy * dy)))
    const distance = Math.hypot(a.x + t * dx - at.x, a.y + t * dy - at.y)
    if (distance < nearest) {
      nearest = distance
      segment = i
    }
  }
  return segment
}

// Walk a few screen pixels in each direction from the supplied point.
// Follow bends, skip duplicate vertices and stop at either end of the leg.
function gateStroke(shape: XY[], segment: number, at: XY, scale: number) {
  function side(index: number, step: number) {
    const points: string[] = []
    let remaining = 6
    let x = 0, y = 0
    for (let i = index; shape[i] && remaining > 0; i += step) {
      const dx = (shape[i]!.x - at.x) * scale - x
      const dy = (shape[i]!.y - at.y) * scale - y
      const length = Math.hypot(dx, dy)
      if (!length) continue
      const fraction = Math.min(1, remaining / length)
      x += dx * fraction
      y += dy * fraction
      points.push(x + ',' + y)
      remaining -= length
    }
    return points
  }
  const before = side(segment, -1), after = side(segment + 1, 1)
  // A collapsed leg still needs a visible round line cap at the barrier.
  if (!before.length && !after.length) return '0,0 0,0'
  return [...before.reverse(), '0,0', ...after].join(' ')
}

// Round the artwork only. Keep the whole button tappable and enlarged
// symbols out of the neighbouring button's hit area.
const control = 'grid size-11 place-items-center'
const zoomIcon = 'pointer-events-none size-[min(1em,32px)]'
const empty: MapZone[] = []
type Props = {
  journey: Journey
  zones?: MapZone[]
  visits?: { first: number; count: number }[]
  active?: number
  onZone?: (index: number) => void
  onPick?: (point: Point) => void
  preview?: Point
  onPlaced?: (index: number) => void
}

export default function RouteMap({ journey, zones = empty, visits, active, onZone, onPick, preview, onPlaced }: Props) {
  const paintId = useId()
  const privateColour = 'url(#' + paintId + ')'
  const map = useRef<SVGSVGElement>(null)
  const zoneButtons = useRef(new Map<number, HTMLButtonElement>())
  const restoreZone = useRef<number | null>(null)
  function zoneButton(id: number) {
    return (button: HTMLButtonElement | null) => {
      if (!button) return
      zoneButtons.current.set(id, button)
      return () => {
        if (document.activeElement === button) restoreZone.current = id
        zoneButtons.current.delete(id)
      }
    }
  }
  // The marker and overflow row have different parents. Transfer focus
  // only during the commit that removed the focused button.
  useLayoutEffect(() => {
    const id = restoreZone.current
    restoreZone.current = null
    if (id !== null && document.activeElement === document.body) zoneButtons.current.get(id)?.focus()
  })
  const [tileNotice, setTileNotice] = useState('')
  const [size, setSize] = useState({ width: 320, height: 280 })
  const { width, height } = size
  useLayoutEffect(() => {
    const el = map.current
    if (!el || !window.ResizeObserver) return
    const resize = new ResizeObserver(([entry]) => {
      const rect = entry?.contentRect
      if (rect && rect.width && rect.height) setSize({ width: rect.width, height: rect.height })
    })
    resize.observe(el)
    return () => resize.disconnect()
  }, [])
  const { legs, stops, crossings, overview, pins, tiled, base, world, project, unproject } = useMemo(() => geometry(journey, zones, size), [journey, zones, size])
  const [camera, setCamera] = useState<{ journey: Journey; view: View | 'overview'; selected?: number; zone?: number }>()
  const current = camera?.journey === journey && camera.zone === active ? camera : undefined
  // A prior Fit route or pan should not override a fresh selection.
  if (camera && !current) setCamera(undefined)
  const focus = active === undefined ? undefined : pins[active]
  // Each earlier walk is a strict prefix of the last walk in this visit.
  const groups = visits ?? pins.map((_, first) => ({ first, count: 1 }))
  const walkOrder = groups.flatMap(({ first, count }) => {
    const last = first + count - 1
    const walk = pins[last]?.walk
    if (!walk) return []
    const selected = active !== undefined && active >= first && active <= last
    const label = count === 1 ? 'zone ' + (first + 1) : `zones ${first + 1}–${last + 1}`
    return [{ walk, first, selected, label }]
  })
  // Paint the selected walk last, still beneath the private markings.
  walkOrder.sort((a, b) => Number(a.selected) - Number(b.selected))
  const selectedWalk = walkOrder.find(item => item.selected)
  // Leave room for visible dashes on short walks. The wider driving context
  // would fit an 11 m walk almost entirely under its two endpoint symbols.
  let detail = focus && (selectedWalk
    ? fit(selectedWalk.walk, 24, size)
    : fit([focus.stop, focus.point], 145, size))
  // Aim for 18px between centres, capped at 4px per projected metre.
  // Keep the driving context if even that cannot separate the painted
  // car and zone dots (radii including their strokes).
  if (detail && focus && !selectedWalk && !onPick) {
    const distance = Math.hypot(focus.point.x - focus.stop.x, focus.point.y - focus.stop.y)
    const scale = distance > 0 ? Math.min(4, 18 / distance) : 0
    if (scale > detail.scale && distance * scale > 6.5 + 3.75) detail = { ...detail, scale }
  }
  // Keep the whole visit unless the selected approach loses two dash
  // periods (30px) between its dots. Fit its checked prefix, but still
  // draw the single complete walk so panning reveals the continuation.
  if (detail && focus?.walk && selectedWalk && focus.walk !== selectedWalk.walk && !onPick) {
    const distance = Math.hypot(focus.point.x - focus.stop.x, focus.point.y - focus.stop.y)
    if (distance * detail.scale <= 40) {
      const approach = fit(focus.walk, 24, size)
      if (approach.scale > detail.scale) detail = approach
    }
  }
  const onScreen = (p: XY) => p.x >= 0 && p.x <= width && p.y >= 0 && p.y <= height
  // Pin Tailwind spacing to 4 CSS px on controls, zones and stop callouts
  // so their hit areas match these bounds independently of the root font.
  const controlsLeft = width - 52
  const clearOfControls = (p: XY, halfWidth: number, halfHeight: number) =>
    p.x + halfWidth <= controlsLeft || p.y - halfHeight >= 153
  function projectToScreen(p: XY, camera: View) {
    return { x: width / 2 + (p.x - camera.x) * camera.scale, y: height / 2 + (p.y - camera.y) * camera.scale }
  }
  // Protect each visible endpoint, even if the other end is off screen.
  // Leave the 10px pin radius plus a small gap beside the controls.
  if (detail && detail.scale > overview.scale && focus && !selectedWalk) {
    const camera = detail
    const ends = [stops[0]!, stops.at(-1)!].map(p => projectToScreen(p, camera)).filter(onScreen)
    const shift = Math.max(0, ...ends.filter(p => !clearOfControls(p, 12, 10)).map(p => p.x + 12 - controlsLeft))
    if (shift && ends.every(p => p.x - shift >= 28) &&
      [focus.stop, focus.point].every(p => projectToScreen(p, camera).x - shift >= 48)) {
      detail = { ...camera, x: camera.x + shift / camera.scale }
    } else if (shift && ends.length === 2) {
      // When a pan would hide the opposite endpoint, fit just this
      // selection and the two ends. A long detour can stay outside.
      detail = fit([focus.stop, focus.point, stops[0]!, stops.at(-1)!], 145, size)
    }
  }
  const automatic = detail && detail.scale > overview.scale ? detail : overview
  const view = current?.view === 'overview' ? overview : current?.view ?? automatic
  const move = (next: View | 'overview') => setCamera({ journey, view: next, zone: active })
  function selectZone(index: number) {
    if (onPick) return onPick(zones[index]!.stop)
    if (!onZone) return
    // Reselecting the current zone leaves the active index unchanged.
    if (index === active) setCamera(undefined)
    onZone(index)
  }

  function screen(p: XY) {
    return projectToScreen(p, view)
  }
  function points(path: XY[]) {
    return path.map(screen).map(p => p.x + ',' + p.y).join(' ')
  }
  function pan(dx: number, dy: number, from = view) {
    move({ ...from, x: from.x + dx / from.scale, y: from.y + dy / from.scale })
  }
  function zoom(factor: number) {
    const scale = Math.max(overview.scale, Math.min(Math.max(overview.scale, 20000), view.scale * factor))
    move({ ...view, scale })
  }

  function clearOfPaths(center: XY, paths: XY[][], width: number, height: number) {
    return paths.every(leg => leg.every((point, index) => {
      const a = screen(leg[index - 1] ?? point)
      const b = screen(point)
      const dx = b.x - a.x, dy = b.y - a.y
      // Separating axes for a segment and a box: both screen axes and
      // the segment normal. A nearest-point check can miss a corner.
      if (Math.min(a.x, b.x) > center.x + width || Math.max(a.x, b.x) < center.x - width ||
          Math.min(a.y, b.y) > center.y + height || Math.max(a.y, b.y) < center.y - height) return true
      return Math.abs((center.x - a.x) * dy - (center.y - a.y) * dx) >
        width * Math.abs(dy) + height * Math.abs(dx)
    }))
  }
  const gates = crossings.map(({ gate, path }) => gate ? screen(path[0]!) : null)
  const gatePoints = gates.filter(g => g !== null)
  const occupied: XY[] = [...gatePoints]
  const walks = walkOrder.map(({ walk }) => walk)
  const protectedPaths = [...crossings.filter(c => !c.gate).map(c => c.path), ...walks]
  const anchors = pins.map(pin => screen(pin.point))
  const carStops = pins.map(pin => screen(pin.stop))
  const clearOfAnchors = (p: XY, halfWidth: number, halfHeight: number) =>
    anchors.every(q => Math.abs(q.x - p.x) > halfWidth + 5 || Math.abs(q.y - p.y) > halfHeight + 5)
  const stopPoint = focus && screen(focus.stop)
  const offsets = [[0, -30], [0, 30], [-40, 0], [40, 0], [-40, -30], [40, 30], [-40, 30], [40, -30]] as const
  const stopLabel = stopPoint && (clearOfAnchors(stopPoint, 23, 14) && clearOfPaths(stopPoint, protectedPaths, 27, 18) ? stopPoint :
    offsets.map(([dx, dy]) => ({ x: stopPoint.x + dx, y: stopPoint.y + dy }))
      .find(p => p.x >= 24 && p.x <= width - 24 && p.y >= 15 && p.y <= height - 15 &&
        clearOfControls(p, 24, 15) && clearOfAnchors(p, 23, 14) &&
        [...carStops, ...gatePoints].every(q => Math.abs(q.x - p.x) > 32 || Math.abs(q.y - p.y) > 23) &&
        clearOfPaths(p, protectedPaths, 27, 18)))
  function pick(at: XY) {
    // Pixel rounding must not change the identity of an uncertain stop.
    const tap = screen(at)
    // The rounded badge paints over car dots, including other stops.
    if (stopLabel && active !== undefined &&
        Math.hypot(Math.max(0, Math.abs(tap.x - stopLabel.x) - 15), Math.max(0, Math.abs(tap.y - stopLabel.y) - 6)) <= 8) {
      onPick?.(zones[active]!.stop)
      return
    }
    let nearest = Infinity
    let snapped: Point | undefined
    for (const [i, { stop }] of pins.entries()) {
      const centre = screen(stop)
      const dx = Math.abs(tap.x - centre.x), dy = Math.abs(tap.y - centre.y)
      const distance = Math.hypot(dx, dy)
      if (distance <= 6.5 && distance < nearest) {
        nearest = distance
        snapped = zones[i]!.stop
      }
    }
    const point = snapped ?? unproject(at)
    if (Math.abs(point.latitude) <= 90) onPick?.(point)
  }
  const touch = useMapTouch(view, size, overview.scale, move, onPick ? pick : undefined)
  function clearOfStopSymbols(p: XY, halfWidth: number, halfHeight: number) {
    return clearOfAnchors(p, halfWidth, halfHeight) &&
      (!stopLabel || Math.abs(stopLabel.x - p.x) > halfWidth + 24 || Math.abs(stopLabel.y - p.y) > halfHeight + 15) &&
      carStops.every(q => Math.abs(q.x - p.x) > halfWidth + 8 || Math.abs(q.y - p.y) > halfHeight + 8)
  }
  // Keep labels outside the point symbols, even for a return to the start.
  const labels = stops.filter(stop => stop.ordinal === undefined).map(stop => {
    const { x, y } = screen(stop)
    const candidates = [[0, -36], [0, 36], [48, 0], [-48, 0], [48, -36], [-48, 36], [48, 36], [-48, -36]] as const
    const options = candidates.map(([dx, dy]) => ({ x: x + dx, y: y + dy }))
      .filter(p => p.x >= 28 && p.x <= width - 28 && p.y >= 14 && p.y <= height - 14 &&
        clearOfControls(p, 25, 11) && clearOfStopSymbols(p, 25, 11) &&
        // Even a fallback label must leave the entire private stroke clear.
        // Half of the 50 × 22 label plus the 3px stroke radius.
        clearOfPaths(p, protectedPaths, 28, 14) &&
        gatePoints.every(g => Math.abs(g.x - p.x) > 34 || Math.abs(g.y - p.y) > 20))
    const free = options.filter(p => occupied.every(q => Math.abs(q.x - p.x) > 54 || Math.abs(q.y - p.y) > 29))
    const label = free.find(p => clearOfPaths(p, legs, 34, 20)) ?? free[0] ?? options[0]
    if (label) occupied.push(label)
    return { x, y, label, name: stop.label }
  })

  // Keep the stop at its real position and offset nearby zone numbers.
  // A leader ties each displaced number back to its exact position.
  if (stopLabel) occupied.push(stopLabel)
  const clearOfStops = (p: XY) => carStops.every(q => Math.hypot(p.x - q.x, p.y - q.y) >= 29) &&
    labels.every(q => Math.hypot(p.x - q.x, p.y - q.y) >= 32) &&
    anchors.every(q => Math.hypot(p.x - q.x, p.y - q.y) >= 29) && clearOfPaths(p, protectedPaths, 25, 25)
  const bottomEdge = height - 22
  const visible = (p: XY) => p.x >= 22 && p.x <= width - 22 && p.y >= 22 && p.y <= bottomEdge &&
    clearOfControls(p, 22, 22)
  const reserved = occupied.length
  const markers = anchors.map(anchor => {
    const free = (p: XY) => visible(p) && clearOfStops(p) && occupied.every(q => Math.hypot(p.x - q.x, p.y - q.y) >= 44)
    let pos = anchor
    let crowded = false
    if (onScreen(anchor)) {
      // Try the closest ring first. The wider rings need more angles
      // to find gaps between numbers sharing the same stop.
      for (let ring = 0; ring <= 4 && !free(pos); ring++) {
        const samples = 8 * Math.max(1, ring)
        const radius = ring === 0 ? 34 : 46 * ring
        for (let i = 0; i < samples; i++) {
          const angle = i * 2 * Math.PI / samples
          pos = { x: anchor.x + radius * Math.cos(angle), y: anchor.y + radius * Math.sin(angle) }
          if (free(pos)) break
        }
      }
      crowded = !free(pos)
    }
    if (!crowded && onScreen(anchor)) occupied.push(pos)
    return { anchor, pos, overflow: crowded }
  })
  // When local offsets run out, place the visible set together. A 44px
  // grid preserves individual tap targets even for a shared stop.
  const crowded = markers.some(m => m.overflow)
  if (crowded) {
    const fixed = occupied.slice(0, reserved)
    const cells: (XY & { onDrive: boolean })[] = []
    for (let x = 22; x <= width - 22; x += 44) {
      for (let y = 22; y <= bottomEdge; y += 44) {
        if (visible({ x, y }) && clearOfStops({ x, y }) && fixed.every(q => Math.hypot(x - q.x, y - q.y) >= 44)) {
          cells.push({ x, y, onDrive: !clearOfPaths({ x, y }, legs, 20, 20) })
        }
      }
    }
    const shown = markers.filter(m => onScreen(m.anchor))
    if (cells.length >= shown.length) {
      for (const marker of shown) {
        // Prefer a clear cell within one grid step of the closest one.
        const score = (p: typeof cells[number]) =>
          Math.hypot(marker.anchor.x - p.x, marker.anchor.y - p.y) + (p.onDrive ? 44 : 0)
        const best = cells.reduce((a, b) => score(a) <= score(b) ? a : b)
        marker.pos = best
        marker.overflow = false
        cells.splice(cells.indexOf(best), 1)
      }
      occupied.length = reserved
      for (const marker of shown) occupied.push(marker.pos)
    }
  }
  // Keep the planner's symbols in place. Only the callout moves when
  // several stops share a point, never its end of the leader on the road.
  const callouts: { anchor: XY; pos: XY; ordinal?: number; label: string }[] = []
  const symbols: { anchor: XY; label: string }[] = []
  const outside: { label: string; ordinal: number }[] = []
  function callout(anchor: XY, label: string, ordinal?: number) {
    if (!onScreen(anchor)) {
      if (ordinal !== undefined) outside.push({ label, ordinal })
      return
    }
    symbols.push({ anchor, label })
    const options: (XY & { score: number })[] = []
    for (let y = 22; y <= bottomEdge; y += 22) {
      for (let x = 48; x <= width - 48; x += 22) {
        const p = { x, y }
        const distance = Math.hypot(anchor.x - x, anchor.y - y)
        if (!clearOfControls(p, 48, 22)) continue
        const overlaps = (q: XY, dx: number, dy: number) => Math.abs(q.x - x) < dx && Math.abs(q.y - y) < dy
        if (!clearOfStopSymbols(p, 48, 16) || markers.some(m => !m.overflow && overlaps(m.pos, 70, 44)) ||
            callouts.some(c => overlaps(c.pos, 96, 44))) continue
        const score = distance +
          (overlaps(anchor, 54, 25) || labels.some(l => l.label && overlaps(l.label, 74, 30)) ? 500 : 0)
        options.push({ ...p, score })
      }
    }
    // Check long private paths only until the nearest clear slot is found.
    options.sort((a, b) => a.score - b.score)
    const pos = options.find(p => clearOfPaths(p, protectedPaths, 52, 20) &&
      gatePoints.every(g => Math.abs(g.x - p.x) >= 58 || Math.abs(g.y - p.y) >= 26))
    if (pos) callouts.push({ anchor, label, ordinal, pos })
    else if (ordinal !== undefined) outside.push({ label, ordinal })
  }
  for (const stop of stops) {
    if (stop.ordinal !== undefined) callout(screen(stop), stop.label, stop.ordinal)
  }
  if (preview) callout(screen(project(preview, view.x)), 'Preview')
  // Reserve the numbers first. Names may use the remaining clear space,
  // without moving the route, obscuring a stop or covering a bend.
  const captions: (XY & { half: number; index: number })[] = []
  for (const [index, { pos, overflow }] of markers.entries()) {
    if (overflow) continue
    if (crowded && index !== active) continue
    if (active !== undefined && index !== active) continue
    if (pos.x < 0 || pos.x > width || pos.y < 0 || pos.y > height) continue
    const half = Math.min(78, 10 + [...zones[index]!.name].length * 4)
    const candidates = [
      { x: pos.x + half + 22, y: pos.y }, { x: pos.x - half - 22, y: pos.y },
      { x: pos.x, y: pos.y - 38 }, { x: pos.x, y: pos.y + 38 },
    ]
    const label = candidates.find(p =>
      p.x >= half + 6 && p.x <= width - half - 6 && p.y >= 18 && p.y <= bottomEdge &&
      clearOfControls(p, half + 4, 18) && clearOfStopSymbols(p, half, 14) && (p.x > half + 32 || p.y > 55) &&
      occupied.every(q => q === pos || Math.abs(q.x - p.x) > half + 24 || Math.abs(q.y - p.y) > 36) &&
      callouts.every(q => Math.abs(q.pos.x - p.x) > half + 50 || Math.abs(q.pos.y - p.y) > 36) &&
      captions.every(q => Math.abs(q.x - p.x) > half + q.half + 4 || Math.abs(q.y - p.y) > 32) &&
      clearOfPaths(p, legs, half + 5, 19) && clearOfPaths(p, walks, half + 5, 19))
    if (label) captions.push({ ...label, half, index })
  }
  // Paint sparse, directional chevrons on the road itself. Start
  // spacing afresh on each leg so snapped gaps never get a connector.
  const arrows: { x: number; y: number; angle: number }[] = []
  for (const leg of legs) {
    let before = screen(leg[0]!)
    let next = 60
    for (const point of leg) {
      const after = screen(point)
      const dx = after.x - before.x
      const dy = after.y - before.y
      const length = Math.hypot(dx, dy)
      if (length >= next) {
        const x = before.x + dx * next / length
        const y = before.y + dy * next / length
        if (x >= 0 && x <= width && y >= 0 && y <= height && arrows.length < 60) {
          arrows.push({ x, y, angle: Math.atan2(dy, dx) * 180 / Math.PI })
        }
        next += (Math.floor((length - next) / 108) + 1) * 108
      }
      next -= length
      before = after
    }
  }
  const crossingCount = `${crossings.length} ${crossings.length === 1 ? 'crossing' : 'crossings'}`
  const crossingLabels = crossings.map(({ gate, leg, location }, i) =>
    `${i + 1} · ${gate ? 'Gate' : 'Stretch'} · Leg ${leg} · ${location}`)
  return (
    <div className="review-map relative flex min-h-56 flex-1 flex-col bg-[#eaf0f2] text-sm text-[#112337]">
      <div className="relative min-h-40 flex-1 overflow-hidden">
        <svg ref={map} role="img" aria-label={'Driving route. Drag or use arrow keys to pan.' +
          (walks.length ? ' Dashed lines show walks to zones and back.' : '') +
          (selectedWalk ? ' Walk to ' + selectedWalk.label + ' and back.' : '') +
          (onPick ? ' Tap to preview a stop or press Enter to pick the centre.' : '')} tabIndex={0}
          className="group absolute inset-0 block h-full w-full touch-none cursor-grab select-none *:pointer-events-none focus-visible:outline-offset-[-3px] active:cursor-grabbing"
          viewBox={'0 0 ' + width + ' ' + height}
          {...touch}
          onKeyDown={event => {
            if (onPick && event.key === 'Enter') {
              event.preventDefault()
              pick(view)
              return
            }
            const moves: Record<string, [number, number]> = { ArrowRight: [36, 0], ArrowLeft: [-36, 0], ArrowDown: [0, 36], ArrowUp: [0, -36] }
            const move = moves[event.key]
            if (move) {
              event.preventDefault()
              pan(...move)
            }
          }}
        >
          {crossings.length > 0 && <defs><PrivateRoadPaint id={paintId} /></defs>}
          {tiled && <MapTiles onNotice={setTileNotice} centerX={base.x + view.x / world} centerY={base.y + view.y / world}
            scale={world * view.scale} width={width} height={height} />}
          <g fill="#475569" transform="translate(18,19)">
            <text textAnchor="middle" fontSize="12" fontWeight="bold">N</text>
            <path d="M0 4L6 21L0 17L-6 21Z" />
          </g>
          <g fill="none" stroke="white" strokeWidth="11" strokeLinecap="round" strokeLinejoin="round">
            {legs.map((leg, i) => <polyline key={i} points={points(leg)} />)}
          </g>
          <g fill="none" stroke="#2256dd" strokeWidth="6" strokeLinecap="round" strokeLinejoin="round">
            {legs.map((leg, i) => <polyline key={i} aria-label={'Leg ' + (i + 1)} points={points(leg)} />)}
          </g>
          {arrows.map(({ x, y, angle }, i) => (
            <path key={i} transform={'translate(' + x + ',' + y + ') rotate(' + angle + ')'}
              d="M-5 -4L1 0L-5 4" fill="none" stroke="white" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" />
          ))}
          {walkOrder.map(({ walk, first, label, selected }) => {
            // Keep offscreen bends in the polyline. SVG clips each segment
            // without joining the visible fragments across the viewport.
            const trace = points(walk)
            return (
              <g key={first} strokeLinecap="round" strokeLinejoin="round">
                <polyline aria-hidden="true" points={trace} fill="none" stroke="white" strokeWidth="6" strokeDasharray="6 9" />
                <polyline aria-label={'Walk to ' + label + ' and back'} points={trace}
                  fill="none" stroke="#006451" strokeWidth={selected ? 4 : 3} strokeDasharray="6 9" />
              </g>
            )
          })}
          {labels.map(({ x, y, label, name }) => (
            <g key={name}>
              {label && <line x1={x} y1={y} x2={label.x} y2={label.y} stroke="#334155" strokeWidth="1.5" />}
              <circle cx={x} cy={y} r="8" fill="white" stroke="#0f172a" strokeWidth="3" />
              <circle cx={x} cy={y} r="3" fill="#2256dd" />
            </g>
          ))}
          {callouts.map(({ anchor, pos, label, ordinal }) => (
            <line key={label} stroke="#9a3412" strokeWidth="2" x1={anchor.x} y1={anchor.y} x2={pos.x} y2={pos.y}
              strokeDasharray={ordinal === undefined ? '4 3' : undefined} />
          ))}
          {symbols.map(({ anchor, label }) => (
            <path key={label} stroke="#9a3412" strokeWidth="2" transform={'translate(' + anchor.x + ',' + anchor.y + ')'}
              d="M0 -7L7 0L0 7L-7 0Z" fill="#ffedd5" />
          ))}
          {crossings.map(({ path, gate }, i) => !gate && (
            <polyline key={i} aria-label={'Private stretch ' + (i + 1)} points={points(path)}
              fill="none" stroke={privateColour} strokeWidth="6" strokeLinejoin="round" strokeLinecap="round" />
          ))}
          {stopPoint && stopLabel && stopPoint !== stopLabel &&
            <line x1={stopPoint.x} y1={stopPoint.y} x2={stopLabel.x} y2={stopLabel.y} stroke="#112337" strokeWidth="1.5" />}
          {carStops.map((at, i) => (
            <circle key={i} cx={at.x} cy={at.y} r="5" stroke="#112337" strokeWidth="3" fill="white" />
          ))}
          {labels.map(({ label, name }) => label && (
            <g key={name} transform={'translate(' + label.x + ',' + label.y + ')'}>
              <rect x="-25" y="-11" width="50" height="22" rx="6" fill="#0f172a" />
              <text y="4.5" fontSize="13" fill="white" textAnchor="middle" fontWeight="600">{name}</text>
            </g>
          ))}
          {gates.map((gate, i) => {
            const { segment, path, leg } = crossings[i]!
            if (!gate || segment === undefined) return null
            return (
              <g key={i} aria-label={'Private gate ' + (i + 1)} transform={'translate(' + gate.x + ',' + gate.y + ')'}>
                <polyline points={gateStroke(legs[leg - 1]!, segment, path[0]!, view.scale)}
                  fill="none" stroke={privateColour} strokeWidth="6" strokeLinejoin="round" strokeLinecap="round" />
              </g>
            )
          })}
          {stopLabel && (
            <g transform={'translate(' + stopLabel.x + ',' + stopLabel.y + ')'}>
              <rect x="-22" y="-13" width="44" height="26" rx="7" stroke="white" strokeWidth="2" fill="#112337" />
              <text fill="white" textAnchor="middle" y="4" fontSize="12" fontWeight="bold">Stop</text>
            </g>
          )}
          {markers.map(({ anchor, pos, overflow }, i) => <g key={i}>
            {!overflow && <line x1={anchor.x} x2={pos.x} y1={anchor.y} y2={pos.y} stroke="#112337" strokeOpacity={crowded && i !== active ? 0.5 : 1} strokeWidth="1.5" />}
            <circle data-zone-id={zones[i]!.id} cx={anchor.x} cy={anchor.y} r="3" fill="#007664" stroke="white" strokeWidth="1.5" />
          </g>)}
          {onPick && <path transform={'translate(' + width / 2 + ',' + height / 2 + ')'}
            className="hidden group-focus-visible:block" d="M-12 0H-4M4 0H12M0 -12V-4M0 4V12"
            stroke="#9a3412" strokeWidth="2" />}
        </svg>
        {callouts.map(({ pos, label, ordinal }) => {
          const style = { left: pos.x, top: pos.y }
          const badge = <span className="max-w-24 truncate rounded-lg bg-orange-900 px-2 py-1 text-[13px] font-semibold leading-5 text-white shadow-sm">{label}</span>
          const classes = 'absolute grid h-11 w-24 -translate-1/2 place-items-center [--spacing:4px]'
          return ordinal !== undefined && onPlaced && !onPick
            ? <button type="button" key={label} aria-label={label} style={style} className={classes + ' touch-none'} {...touch}
                onClick={() => onPlaced(ordinal)}>{badge}</button>
            : <span key={label} role="img" aria-label={ordinal === undefined ? 'Stop preview' : label}
                style={style} className={classes + ' pointer-events-none'}>{badge}</span>
        })}
        {markers.map(({ anchor, pos, overflow }, i) => !overflow && (
          <button type="button" key={zones[i]!.id} ref={zoneButton(zones[i]!.id)} {...touch}
            onClick={() => selectZone(i)} aria-pressed={active === i}
            aria-label={'Zone ' + (i + 1) + ', ' + zones[i]!.name}
            onFocus={() => {
              if (!onScreen(anchor)) move({ ...pins[i]!.point, scale: view.scale })
            }}
            style={{ left: onScreen(anchor) ? pos.x : -44, top: onScreen(anchor) ? pos.y : -44 }}
            className="group absolute grid size-11 touch-none -translate-1/2 place-items-center rounded-full [--spacing:4px] aria-pressed:z-10">
            <span className={'pointer-events-none grid place-items-center rounded-full bg-[#007664] font-bold leading-none text-white shadow-[0_2px_7px_#092b3c70] ring-white group-aria-pressed:size-10 group-aria-pressed:bg-[#112337] ' +
              (crowded ? 'size-7 text-sm ring-2' : 'size-9 text-[17px] ring-[3px]')}>
              {i + 1}
            </span>
          </button>
        ))}
        {captions.map(({ x, y, half, index }) => (
          <span key={index} aria-hidden="true"
            className="pointer-events-none absolute -translate-x-1/2 -translate-y-1/2 truncate rounded-lg bg-white/95 px-2 py-1 text-[13px] font-semibold text-[#073f3b] shadow-sm"
            style={{ left: x, top: y, maxWidth: half * 2 }}>
            {zones[index]!.name}
          </span>
        ))}
        <div className="absolute right-2 top-3 flex flex-col gap-2 text-xl font-medium leading-none [--spacing:4px]">
          <button type="button" className={control + ' group'} aria-label="Fit route" onClick={() => move('overview')}>
            <svg className="pointer-events-none size-11 rounded-full bg-white p-3 shadow-[0_2px_10px_#16304720] group-active:bg-slate-100"
              viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M3 9V4h5m8 0h5v5M3 15v5h5m8 0h5v-5M8 13l3-4 3 6 2-3" />
            </svg>
          </button>
          <div className="rounded-full bg-white shadow-sm">
            <button type="button" className={control} aria-label="Zoom in" onClick={() => zoom(2)}>
              <svg className={zoomIcon} viewBox="0 0 24 24" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                <path d="M5 12h14M12 5v14" />
              </svg>
            </button>
            <div className="mx-3 h-px bg-slate-100" />
            <button type="button" className={control} aria-label="Zoom out" onClick={() => zoom(0.5)}>
              <svg className={zoomIcon} viewBox="0 0 24 24" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                <path d="M5 12h14" />
              </svg>
            </button>
          </div>
        </div>
      </div>
      {import.meta.env.VITE_LOCAL_MAP_TILES === 'true' && (
        // Stack before splitting either label's longest word. Size the status cell
        // for both notices even when healthy so coverage never resizes the map.
        <div className="flex min-h-9 shrink-0 flex-wrap items-center gap-x-1 bg-white px-[8px] wrap-break-word text-slate-800">
          <span role="status" className="grid min-w-0 flex-[1_1_min-content] text-sm leading-4 font-semibold
            before:invisible before:[grid-area:1/1] before:content-['Map_unavailable']
            after:invisible after:[grid-area:1/1] after:content-['Map_incomplete']">
            <span className="[grid-area:1/1]">{tiled ? tileNotice : 'Map unavailable'}</span>
          </span>
          <a className="min-w-0 flex-[1_1_min-content] text-right text-xs leading-4 underline" href="https://www.openstreetmap.org/copyright" referrerPolicy="no-referrer" rel="noreferrer" target="_blank">© OpenStreetMap contributors</a>
        </div>
      )}
      {markers.some(m => m.overflow) && (
        <div className="flex shrink-0 gap-2 overflow-x-auto bg-white px-2">
          {markers.map(({ overflow }, i) => overflow && (
            <button type="button" key={zones[i]!.id} ref={zoneButton(zones[i]!.id)} aria-pressed={active === i}
              className="min-h-11 shrink-0 px-2 font-semibold text-[#007664] underline aria-pressed:text-[#112337]"
              onClick={() => selectZone(i)}>
              Zone {i + 1}, {zones[i]!.name}
            </button>
          ))}
        </div>
      )}
      {outside.length > 0 && onPlaced && !onPick && (
        <div className="flex shrink-0 gap-2 overflow-x-auto bg-white px-2">
          {outside.map(({ label, ordinal }) => (
            <button key={label} type="button" className="min-h-11 shrink-0 px-2 font-semibold text-orange-900 underline"
              onClick={() => onPlaced(ordinal)}>{label}</button>
          ))}
        </div>
      )}
      {crossings.length > 0 && <div className="mx-auto flex w-full max-w-xl flex-wrap items-center justify-between gap-x-1 bg-white px-4 pt-1.5 text-[13px] font-medium">
        <span className="flex items-center gap-1">
          <svg width="28" height="12" aria-hidden="true">
            <line x1="4" y1="6" x2="24" y2="6" stroke={privateColour} strokeWidth="6" strokeLinecap="round" />
          </svg>
          Private property
        </span>
        <div className="relative min-w-11 flex-1 text-slate-600 focus-within:outline-2">
          <span aria-hidden="true" className="flex min-h-11 items-center justify-end gap-1 text-right whitespace-normal wrap-anywhere">
            {current?.selected === undefined ? crossingCount : crossingLabels[current.selected]}
            <svg width="12" height="12" className="shrink-0" fill="none" stroke="currentColor" strokeWidth="2">
              <path d="M2 4l4 4 4-4" />
            </svg>
          </span>
          <select aria-label="Jump to a private crossing" className="absolute inset-0 h-full w-full opacity-0"
            value={current?.selected ?? ''}
            onChange={event => {
              map.current?.scrollIntoView?.({ block: 'nearest' })
              if (!event.target.value) {
                setCamera(undefined)
                return
              }
              const i = Number(event.target.value)
              const { path, gate } = crossings[i]!
              const detail = fit(path, gate ? 60 : 0.01, size)
              setCamera({ journey, zone: active, selected: i, view: { ...detail, scale: Math.max(overview.scale, detail.scale) } })
            }}>
            <option value="">{crossingCount}</option>
            {crossingLabels.map((label, i) => <option key={i} value={i}>{label}</option>)}
          </select>
        </div>
      </div>}
    </div>
  )
}
