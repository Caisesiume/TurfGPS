import { useCallback, useEffect, useState } from 'react'

type View = { centerX: number, centerY: number, scale: number, width: number, height: number }
type Placement = { x: number, y: number, size: number }

const previewMaxZoom = 16
type ReportMissing = (path: string, missing: boolean) => void

function visibleTiles({ centerX, centerY, scale, width, height }: View, missing: Set<string>) {
  const tiles = new Map<string, Placement[]>()
  if (![centerX, centerY, scale, width, height].every(Number.isFinite)
    || scale <= 0 || width <= 0 || height <= 0 || centerY < 0 || centerY > 1) return tiles

  const left = (centerX % 1) * scale - width / 2
  const top = centerY * scale - height / 2
  // Prefer a complete lower-resolution background to a partial grid on large screens.
  const zoom = Math.min(18, Math.max(0, Math.round(Math.log2(scale / 256))))
  for (let z = zoom; z >= 0; z--) {
    // Reserve room for all potential ancestors, but request only missing tiles' parents.
    let budget = 32
    const parents = new Set<string>()
    for (let level = z; level >= Math.min(z, previewMaxZoom); level--) {
      const count = 2 ** level
      const size = scale / count
      const x0 = Math.floor(left / size)
      const x1 = Math.ceil((left + width) / size)
      const y0 = Math.max(0, Math.floor(top / size))
      const y1 = Math.min(count, Math.ceil((top + height) / size))
      budget -= (x1 - x0) * (y1 - y0)
      if (budget < 0 || y1 <= y0) break

      for (let x = x0; x < x1; x++) {
        const wrapped = ((x % count) + count) % count
        for (let y = y0; y < y1; y++) {
          // Keep the unwrapped column for placement, even west of the date line.
          if (level !== z && !parents.has(`${level}/${x}/${y}`)) continue
          const path = `/tiles/${level}/${wrapped}/${y}.png`
          const copies = tiles.get(path) ?? []
          copies.push({ x: x * size - left, y: y * size - top, size })
          tiles.set(path, copies)
          if (missing.has(path)) parents.add(`${level - 1}/${Math.floor(x / 2)}/${Math.floor(y / 2)}`)
        }
      }
    }
    if (budget >= 0 && tiles.size) break
    tiles.clear()
  }
  return tiles
}

function Tile({ path, copies, report }: { path: string, copies: Placement[], report: ReportMissing }) {
  const [href, setHref] = useState<string>()
  useEffect(() => {
    const controller = new AbortController()
    let url: string | undefined
    let missing = false
    function unavailable() {
      if (controller.signal.aborted) return
      missing = true
      report(path, true)
    }
    async function load() {
      const response = await fetch(path, {
        mode: 'same-origin', redirect: 'error', credentials: 'omit',
        referrerPolicy: 'no-referrer', signal: controller.signal,
      })
      if (response.status === 404 || response.status === 410) return unavailable()
      if (!response.ok || controller.signal.aborted) return
      const blob = await response.blob()
      if (blob.type !== 'image/png') return unavailable()
      if (controller.signal.aborted) return
      url = URL.createObjectURL(blob)
      setHref(url)
    }
    // Skip transient tiles during pan and pinch. Missing tiles leave the base visible.
    const timer = setTimeout(() => { void load().catch(() => {}) }, 100)
    return () => {
      clearTimeout(timer)
      controller.abort()
      if (missing) report(path, false)
      if (url) URL.revokeObjectURL(url)
    }
  }, [path, report])
  return href && copies.map(({ x, y, size }, index) => (
    <image key={index} href={href} x={x} y={y} width={size} height={size}
      onError={() => setHref(undefined)} />
  ))
}

export default function MapTiles(view: View) {
  const [missing, setMissing] = useState(() => new Set<string>())
  const report = useCallback<ReportMissing>((path, absent) => {
    setMissing(previous => {
      const next = new Set(previous)
      if (absent) next.add(path)
      else next.delete(path)
      return next
    })
  }, [])
  return (
    <g aria-hidden="true" pointerEvents="none">
      <rect width={view.width} height={view.height} fill="#eef0ec" />
      {import.meta.env.VITE_LOCAL_MAP_TILES === 'true' &&
        Array.from(visibleTiles(view, missing))
          .reverse() // Paint shared ancestors behind any higher-resolution siblings.
          .map(([path, copies]) => <Tile key={path} path={path} copies={copies} report={report} />)}
    </g>
  )
}
