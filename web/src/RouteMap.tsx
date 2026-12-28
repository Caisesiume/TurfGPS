import { useId, useMemo, useRef, useState } from 'react'
import type { Journey, Mark, Point } from './journey'

type XY = { x: number; y: number }
type View = XY & { scale: number }

function fit(points: XY[], minimumSpan: number): View {
  let left = Infinity, right = -Infinity, top = Infinity, bottom = -Infinity
  for (const { x, y } of points) {
    left = Math.min(left, x)
    right = Math.max(right, x)
    top = Math.min(top, y)
    bottom = Math.max(bottom, y)
  }
  return {
    x: (left + right) / 2, y: (top + bottom) / 2,
    scale: Math.min(196 / Math.max(minimumSpan, right - left), 164 / Math.max(minimumSpan, bottom - top)),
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

function geometry(journey: Journey) {
  // Local equirectangular projection in approximate metres. Follow each
  // successive longitude across ±180°, including on the way back.
  const origin = journey.locations[0]!
  const east = 111195 * Math.max(1e-8, Math.cos(origin.latitude * Math.PI / 180))
  function project(p: Point, near: number): XY {
    const delta = p.longitude - origin.longitude
    return {
      x: (delta + 360 * Math.round((near / east - delta) / 360)) * east,
      y: (origin.latitude - p.latitude) * 111195,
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
  const overview = fit([...legs.flat(), ...stops, ...crossings.flatMap(c => c.path)], 1)
  return { legs, stops, crossings, overview }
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

const controls = 'min-h-11 min-w-11 rounded-lg border border-slate-200 bg-white px-3 font-semibold shadow-sm hover:bg-slate-50 active:bg-slate-100'

export default function RouteMap({ journey }: { journey: Journey }) {
  const id = useId()
  const paint = 'url(#' + id + ')'
  const { legs, stops, crossings, overview } = useMemo(() => geometry(journey), [journey])
  const [camera, setCamera] = useState<{ journey: Journey; view: View; selected?: number }>()
  const current = camera?.journey === journey ? camera : undefined
  const view = current?.view ?? overview
  const map = useRef<SVGSVGElement>(null)
  const drag = useRef<{ pointer: number; view: View; x: number; y: number } | null>(null)
  function screen(p: XY) {
    return { x: 160 + (p.x - view.x) * view.scale, y: 140 + (p.y - view.y) * view.scale }
  }
  function points(path: XY[]) {
    return path.map(screen).map(p => p.x + ',' + p.y).join(' ')
  }
  function pan(dx: number, dy: number, from = view) {
    setCamera({ journey, view: { ...from, x: from.x + dx / from.scale, y: from.y + dy / from.scale } })
  }
  function zoom(factor: number) {
    const scale = Math.max(overview.scale, Math.min(Math.max(overview.scale, 20000), view.scale * factor))
    setCamera({ journey, view: { ...view, scale } })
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
    if (anchor.x < 0 || anchor.x > 320 || anchor.y < 0 || anchor.y > 280) {
      if (anchor.x < -22 || anchor.x > 342 || anchor.y < -22 || anchor.y > 302) return anchor
      return clearOfPaths(anchor, stretches, 31, 31) ? anchor : undefined
    }
    const directions = [[0, -1], [0, 1], [1, 0], [-1, 0], [1, -1], [-1, 1], [1, 1], [-1, -1]] as const
    const options = [anchor]
    for (const distance of [36, 72]) {
      for (const [dx, dy] of directions) {
        const x = anchor.x + dx * distance, y = anchor.y + dy * distance
        if (x >= 22 && x <= 298 && y >= 22 && y <= 258) options.push({ x, y })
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
      .filter(p => p.x >= 28 && p.x <= 292 && p.y >= 14 && p.y <= 266)
    const free = options.filter(p => occupied.every(q => Math.abs(q.x - p.x) > 54 || Math.abs(q.y - p.y) > 29))
    const label = free.find(p => clearOfPaths(p, legs, 34, 20)) ?? free[0] ?? options[0]
    if (label) occupied.push(label)
    return { x, y, label, name: stop.label }
  })

  return (
    <div className="space-y-2 text-sm text-slate-900">
      <div className="relative overflow-hidden rounded-xl border border-slate-300 bg-slate-50">
        <svg ref={map} role="img" aria-label="Driving route. Drag or use arrow keys to pan." tabIndex={0}
          className="block w-full touch-none cursor-grab select-none focus-visible:outline-offset-[-3px] active:cursor-grabbing"
          viewBox="0 0 320 280"
          onKeyDown={event => {
            const moves: Record<string, [number, number]> = { ArrowRight: [36, 0], ArrowLeft: [-36, 0], ArrowDown: [0, 36], ArrowUp: [0, -36] }
            const move = moves[event.key]
            if (move) {
              event.preventDefault()
              pan(...move)
            }
          }}
          onPointerDown={event => {
            if (!event.isPrimary || event.button !== 0) return
            event.currentTarget.setPointerCapture(event.pointerId)
            drag.current = { pointer: event.pointerId, view, x: event.clientX, y: event.clientY }
          }}
          onPointerMove={event => {
            const start = drag.current
            if (start?.pointer !== event.pointerId) return
            const ratio = 320 / event.currentTarget.getBoundingClientRect().width
            pan((start.x - event.clientX) * ratio, (start.y - event.clientY) * ratio, start.view)
          }}
          onLostPointerCapture={() => { drag.current = null }}
        >
          <defs>
            <Stripes id={id} />
            <pattern id={id + 'grid'} width="24" height="24" patternUnits="userSpaceOnUse">
              <circle cx="1" cy="1" r="1" fill="#cbd5e1" />
            </pattern>
          </defs>
          <rect width="320" height="280" fill={'url(#' + id + 'grid)'} />
          <g fill="#475569" transform="translate(18,19)">
            <text textAnchor="middle" fontSize="12" fontWeight="bold">N</text>
            <path d="M0 4L6 21L0 17L-6 21Z" />
          </g>
          <g fill="none" stroke="#0f766e" strokeWidth="6" strokeLinecap="round" strokeLinejoin="round">
            {legs.map((leg, i) => <polyline key={i} aria-label={'Leg ' + (i + 1)} points={points(leg)} />)}
          </g>
          {labels.map(({ x, y, label, name }) => (
            <g key={name}>
              {label && <line x1={x} y1={y} x2={label.x} y2={label.y} stroke="#334155" strokeWidth="1.5" />}
              <circle cx={x} cy={y} r="8" fill="white" stroke="#0f172a" strokeWidth="3" />
              <circle cx={x} cy={y} r="3" fill="#0f766e" />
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
        </svg>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" className={controls} onClick={() => setCamera(undefined)}>Fit route</button>
        <span className="mx-auto text-xs text-slate-600">Drag to pan</span>
        <span className="flex gap-1 text-xl">
          <button type="button" className={controls} aria-label="Zoom out" onClick={() => zoom(0.5)}>−</button>
          <button type="button" className={controls} aria-label="Zoom in" onClick={() => zoom(2)}>+</button>
        </span>
      </div>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 font-medium">
        <span className="flex items-center gap-2"><span className="h-1.5 w-6 rounded-full bg-teal-700" />Route</span>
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
      </div>
      {crossings.length > 0 && (
        <div role="group" aria-label="Jump to a private crossing" className="flex max-h-28 flex-wrap gap-2 overflow-y-auto p-1">
          {crossings.map(({ gate, path, leg, location }, i) => (
            <button type="button" key={i} aria-pressed={current?.selected === i}
              className={controls + ' aria-pressed:border-amber-800 aria-pressed:bg-amber-100 aria-pressed:text-amber-950'}
              onClick={() => {
                map.current?.scrollIntoView?.({ block: 'nearest' })
                const detail = fit(path, gate ? 60 : 0.01)
                setCamera({ journey, selected: i, view: { ...detail, scale: Math.max(overview.scale, detail.scale) } })
              }}
            >{i + 1} · {gate ? 'Gate' : 'Stretch'} · Leg {leg} · {location}</button>
          ))}
        </div>
      )}
    </div>
  )
}
