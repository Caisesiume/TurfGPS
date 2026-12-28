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
  const legs = journey.legs.map(leg => leg.shape.map(p => {
    const point = project(p, previous)
    previous = point.x
    return point
  }))
  const stops = journey.locations.map((p, i) => ({
    ...project(p, legs[i]?.[0]?.x ?? legs[i - 1]?.at(-1)?.x ?? 0),
    label: i === 0 ? 'Start' : i === journey.locations.length - 1 ? 'End' : 'Via ' + i,
  }))
  const crossings = journey.legs.flatMap((leg, i) => (leg.marked ?? []).map(mark => {
    const shape = legs[i]!
    const gate = mark.kind === 'barrier'
    const path = gate ? [project(mark.at!, shape[mark.from]!.x)] : shape.slice(mark.from, mark.to + 1)
    const location = crossingLocation(mark, leg.shape, stops[i]!.label, stops[i + 1]!.label)
    return { gate, path, leg: i + 1, location }
  }))
  previous = 0
  const pins = zones.map(zone => {
    const stop = project(zone.stop, previous)
    previous = stop.x
    return { point: project(zone, stop.x), stop }
  })
  const overview = fit([...legs.flat(), ...stops, ...crossings.flatMap(c => c.path), ...pins.flatMap(p => [p.point, p.stop])], 12, size)
  return { legs, stops, crossings, pins, overview, tiled, base, world }
}

function Stripes({ id }: { id: string }) {
  return (
    <pattern id={id} width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(40)">
      <rect width="8" height="8" fill="#fcd34d" />
      <rect width="4" height="8" fill="#291704" />
    </pattern>
  )
}

function GateRing({ paint }: { paint: string }) {
  return <circle r="18" fill="none" stroke={paint} strokeWidth="5" pathLength="100" strokeDasharray="20 5" />
}

function Gate({ paint }: { paint: string }) {
  return (
    <>
      <circle r="17" fill="white" />
      <circle r="15" fill={paint} stroke="#291704" strokeWidth="2" />
      <circle r="10" fill="#fffbeb" />
      <path d="M-6 5V-5M6 5V-5M-6 -3H6L-6 3H6" fill="none" stroke="#291704" strokeWidth="2" strokeLinecap="round" />
    </>
  )
}

const controls = 'grid min-h-11 min-w-11 place-items-center rounded-full bg-white text-[#112337] shadow-[0_2px_10px_#16304720] active:bg-slate-100'
const empty: MapZone[] = []
type Props = {
  journey: Journey
  zones?: MapZone[]
  active?: number
  onZone?: (index: number) => void
}

export default function RouteMap({ journey, zones = empty, active, onZone }: Props) {
  const id = useId()
  const paint = 'url(#' + id + ')'
  const map = useRef<SVGSVGElement>(null)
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
  const { legs, stops, crossings, overview, pins, tiled, base, world } = useMemo(() => geometry(journey, zones, size), [journey, zones, size])
  const [camera, setCamera] = useState<{ journey: Journey; view: View; selected?: number; zone?: number; size: Size }>()
  const current = camera?.journey === journey && camera.zone === active && camera.size === size ? camera : undefined
  const focus = active === undefined ? undefined : pins[active]
  const detail = focus && fit([focus.stop, focus.point], 145, size)
  const view = current?.view ?? (detail && detail.scale > overview.scale ? detail : overview)
  const move = (next: View) => setCamera({ journey, view: next, zone: active, size })
  const touch = useMapTouch(view, size, overview.scale, move)
  function screen(p: XY) {
    return { x: width / 2 + (p.x - view.x) * view.scale, y: height / 2 + (p.y - view.y) * view.scale }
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
      const t = Math.max(0, Math.min(1, ((center.x - a.x) * dx + (center.y - a.y) * dy) / (dx * dx + dy * dy || 1)))
      return Math.abs(a.x + t * dx - center.x) > width || Math.abs(a.y + t * dy - center.y) > height
    }))
  }
  // Move only the symbol, leaving a leader at the supplied gate point.
  // Reserve space for the selected gate outline and stretch casing too.
  const stretches = crossings.filter(c => !c.gate).map(c => c.path)
  const occupied: XY[] = []
  function gatePosition(anchor: XY) {
    if (anchor.x < 0 || anchor.x > width || anchor.y < 0 || anchor.y > height) {
      if (anchor.x < -22 || anchor.x > 342 || anchor.y < -22 || anchor.y > 302) return anchor
      return clearOfPaths(anchor, stretches, 31, 31) ? anchor : undefined
    }
    const directions = [[0, -1], [0, 1], [1, 0], [-1, 0], [1, -1], [-1, 1], [1, 1], [-1, -1]] as const
    const options = [anchor]
    for (const distance of [36, 72]) {
      for (const [dx, dy] of directions) {
        const x = anchor.x + dx * distance, y = anchor.y + dy * distance
        if (x >= 22 && x <= width - 22 && y >= 22 && y <= height - 22) options.push({ x, y })
      }
    }
    let fallback: XY | undefined
    for (const p of options) {
      if (!clearOfPaths(p, stretches, 31, 31)) continue
      fallback ??= p
      if (occupied.every(q => Math.hypot(q.x - p.x, q.y - p.y) >= 40)) return p
    }
    return fallback
  }
  const gates = crossings.map(({ gate, path }) => {
    if (!gate) return null
    const anchor = screen(path[0]!)
    const symbol = gatePosition(anchor)
    // With no clear position, keep the point hollow and show its icon in the key.
    const position = symbol ?? anchor
    occupied.push(position)
    return { anchor, hollow: !symbol, dx: position.x - anchor.x, dy: position.y - anchor.y }
  })
  // Keep labels outside the point symbols, even for a return to the start.
  const labels = stops.map(stop => {
    const { x, y } = screen(stop)
    const candidates = [[0, -36], [0, 36], [48, 0], [-48, 0], [48, -36], [-48, 36], [48, 36], [-48, -36]] as const
    const options = candidates.map(([dx, dy]) => ({ x: x + dx, y: y + dy }))
      .filter(p => p.x >= 28 && p.x <= width - 28 && p.y >= 14 && p.y <= height - 14)
    const free = options.filter(p => occupied.every(q => Math.abs(q.x - p.x) > 54 || Math.abs(q.y - p.y) > 29))
    const label = free.find(p => clearOfPaths(p, legs, 34, 20)) ?? free[0] ?? options[0]
    if (label) occupied.push(label)
    return { x, y, label, name: stop.label }
  })

  // Keep the stop at its real position and offset nearby zone numbers.
  // A leader ties each displaced number back to its exact position.
  if (focus) occupied.push(screen(focus.stop))
  const markers = pins.map(({ point }) => {
    const anchor = screen(point)
    const free = (p: XY) => p.x >= 20 && p.x <= width - 20 && p.y >= 22 && p.y <= height - 22 &&
      occupied.every(q => Math.hypot(p.x - q.x, p.y - q.y) >= 44)
    let pos = anchor
    if (anchor.x >= 0 && anchor.x <= width && anchor.y >= 0 && anchor.y <= height) {
      for (let k = 0; k < 24 && !free(pos); k++) {
        const angle = k * Math.PI / 4
        const radius = 46 * (1 + Math.floor(k / 8))
        pos = { x: anchor.x + radius * Math.cos(angle), y: anchor.y + radius * Math.sin(angle) }
      }
      if (!free(pos)) pos = anchor
    }
    occupied.push(pos)
    return { anchor, pos }
  })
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
  return (
    <div className="relative flex min-h-56 flex-1 flex-col bg-[#eaf0f2] text-sm text-[#112337]">
      <div className="relative min-h-40 flex-1 overflow-hidden">
        <svg ref={map} role="img" aria-label="Driving route. Drag or use arrow keys to pan." tabIndex={0}
          className="absolute inset-0 block h-full w-full touch-none cursor-grab select-none focus-visible:outline-offset-[-3px] active:cursor-grabbing"
          viewBox={'0 0 ' + width + ' ' + height}
          {...touch}
          onKeyDown={event => {
            const moves: Record<string, [number, number]> = { ArrowRight: [36, 0], ArrowLeft: [-36, 0], ArrowDown: [0, 36], ArrowUp: [0, -36] }
            const move = moves[event.key]
            if (move) {
              event.preventDefault()
              pan(...move)
            }
          }}
        >
          <defs><Stripes id={id} /></defs>
          {tiled && <MapTiles centerX={base.x + view.x / world} centerY={base.y + view.y / world}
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
              d="M-3 -3L1 0L-3 3" fill="none" stroke="white" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
          ))}
          {labels.map(({ x, y, label, name }) => (
            <g key={name}>
              {label && <line x1={x} y1={y} x2={label.x} y2={label.y} stroke="#334155" strokeWidth="1.5" />}
              <circle cx={x} cy={y} r="8" fill="white" stroke="#0f172a" strokeWidth="3" />
              <circle cx={x} cy={y} r="3" fill="#2256dd" />
            </g>
          ))}
          {crossings.map(({ path, gate }, i) => {
            if (gate) return null
            const first = screen(path[0]!)
            const tiny = path.every(p => Math.hypot(screen(p).x - first.x, screen(p).y - first.y) < 20)
            return (
              <g key={i} fill="none" strokeLinejoin="round">
                <polyline points={points(path)} stroke={current?.selected === i ? '#b45309' : '#291704'} strokeWidth={current?.selected === i ? 19 : 15} />
                <polyline aria-label={'Private stretch ' + (i + 1)} points={points(path)} stroke={paint} strokeWidth="11" />
                {tiny && <circle cx={first.x} cy={first.y} r="21" stroke={paint} strokeWidth="6" />}
              </g>
            )
          })}
          {labels.map(({ label, name }) => label && (
            <g key={name} transform={'translate(' + label.x + ',' + label.y + ')'}>
              <rect x="-25" y="-11" width="50" height="22" rx="6" fill="#0f172a" />
              <text y="4.5" fontSize="13" fill="white" textAnchor="middle" fontWeight="600">{name}</text>
            </g>
          ))}
          {gates.map((gate, i) => gate && (
            <g key={i} aria-label={'Private gate ' + (i + 1)} transform={'translate(' + gate.anchor.x + ',' + gate.anchor.y + ')'}>
              {(gate.dx !== 0 || gate.dy !== 0) && (
                <line x2={gate.dx} y2={gate.dy} stroke="#291704" strokeWidth="2" />
              )}
              <g transform={'translate(' + gate.dx + ',' + gate.dy + ')'}>
                {current?.selected === i && <circle r={gate.hollow ? 22 : 20} fill="none" stroke="#b45309" strokeWidth="3" />}
                {gate.hollow ? <GateRing paint={paint} /> : <Gate paint={paint} />}
              </g>
            </g>
          ))}
          {markers.map(({ anchor, pos }, i) => <g key={i}>
            <line x1={anchor.x} x2={pos.x} y1={anchor.y} y2={pos.y} stroke="#112337" strokeWidth="1.5" />
            <circle cx={anchor.x} cy={anchor.y} r="3" fill="#112337" />
          </g>)}
          {focus && (
            <g transform={'translate(' + screen(focus.stop).x + ' ' + screen(focus.stop).y + ')'}>
              <rect x="-22" y="-13" width="44" height="26" rx="7" stroke="white" strokeWidth="2" fill="#112337" />
              <text fill="white" textAnchor="middle" y="4" fontSize="12" fontWeight="bold">Stop</text>
            </g>
          )}
        </svg>
        {markers.map(({ pos }, i) => (
          <button type="button" key={i} onClick={() => onZone?.(i)} aria-pressed={active === i}
            aria-label={'Zone ' + (i + 1) + ', ' + zones[i]!.name}
            style={{ left: pos.x, top: pos.y }}
            className="group absolute grid size-11 -translate-1/2 place-items-center rounded-full aria-pressed:z-10">
            <span className="grid size-8 place-items-center rounded-full border-[2.5px] border-[#112337] bg-[#a0eccb] font-bold text-[#112337] shadow-md ring-2 ring-white group-aria-pressed:size-10 group-aria-pressed:bg-[#112337] group-aria-pressed:text-white">
              {i + 1}
            </span>
          </button>
        ))}
        <div className="absolute right-2 top-3 flex flex-col gap-2 text-xl font-medium">
          <button type="button" className={controls} aria-label="Fit route" onClick={() => move(overview)}>
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M3 9V4h5m8 0h5v5M3 15v5h5m8 0h5v-5M8 13l3-4 3 6 2-3" />
            </svg>
          </button>
          <div className="overflow-hidden rounded-full bg-white shadow-sm">
            <button type="button" className="block size-11" aria-label="Zoom in" onClick={() => zoom(2)}>+</button>
            <div className="mx-3 h-px bg-slate-100" />
            <button type="button" className="block size-11" aria-label="Zoom out" onClick={() => zoom(0.5)}>−</button>
          </div>
        </div>
        {tiled && <a className="absolute bottom-0 right-0 bg-white/90 px-1 text-[10px]" href="https://www.openstreetmap.org/copyright" referrerPolicy="no-referrer" rel="noreferrer" target="_blank">© OpenStreetMap contributors</a>}
      </div>
      {crossings.length > 0 && <div className="flex flex-wrap items-center justify-center gap-x-3 bg-white px-2 pt-1 text-xs font-medium">
        <span className="flex items-center gap-2"><span className="h-1.5 w-5 rounded-full bg-[#2256dd]" />Route</span>
        {crossings.length > 0 && (
          <span className="flex items-center gap-1">
            <svg width="66" height="34" aria-hidden="true">
              <defs><Stripes id={id + 'key'} /></defs>
              <rect x="1" y="11" width="26" height="12" fill={'url(#' + id + 'key)'} stroke="#291704" />
              <g transform="translate(48,17)"><Gate paint={'url(#' + id + 'key)'} /></g>
            </svg>
            Private property
          </span>
        )}
        {gates.some(gate => gate?.hollow) && (
          <span className="flex items-center gap-1">
            <svg width="82" height="42" aria-hidden="true">
              <g transform="translate(21,21)"><GateRing paint={'url(#' + id + 'key)'} /></g>
              <g transform="translate(64,21)"><Gate paint={'url(#' + id + 'key)'} /></g>
            </svg>
            Gate
          </span>
        )}
        <select aria-label="Jump to a private crossing" className="min-h-11 max-w-[43%] rounded-full bg-slate-100 px-2 text-xs font-semibold"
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
            setCamera({ journey, size, zone: active, selected: i, view: { ...detail, scale: Math.max(overview.scale, detail.scale) } })
          }}>
          <option value="">{crossings.length} {crossings.length === 1 ? 'crossing' : 'crossings'}</option>
          {crossings.map(({ gate, leg, location }, i) => (
            <option key={i} value={i}>{i + 1} · {gate ? 'Gate' : 'Stretch'} · Leg {leg} · {location}</option>
          ))}
        </select>
      </div>}
    </div>
  )
}
