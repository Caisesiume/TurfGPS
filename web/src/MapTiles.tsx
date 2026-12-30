import { useCallback, useEffect, useLayoutEffect, useState } from 'react'

type View = { centerX: number, centerY: number, scale: number, width: number, height: number }
type Placement = { x: number, y: number, size: number }

const previewMaxZoom = 16
type Result = 'loaded' | 'failed'
type Report = (path: string, result?: Result) => void

function visibleTiles({ centerX, centerY, scale, width, height }: View, results: Map<string, Result>) {
  const tiles = new Map<string, Placement[]>()
  if (![centerX, centerY, scale, width, height].every(Number.isFinite)
    || scale <= 0 || width <= 0 || height <= 0 || centerY < 0 || centerY > 1) return { tiles, notice: 'Map unavailable' }

  const left = (centerX % 1) * scale - width / 2
  const top = centerY * scale - height / 2
  // Prefer a complete lower-resolution background to a partial grid on large screens.
  const zoom = Math.min(18, Math.max(0, Math.round(Math.log2(scale / 256))))
  for (let z = zoom; z >= 0; z--) {
    // Reserve room for all potential ancestors, but request only missing tiles' parents.
    let pending = false
    let covered = false
    let gap = top < 0 || top + height > scale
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
          // A failed child delegates its visible area to its parent.
          const result = results.get(path)
          if (!result) pending = true
          else if (result === 'loaded') covered = true
          else if (level <= previewMaxZoom) gap = true
          else parents.add(`${level - 1}/${Math.floor(x / 2)}/${Math.floor(y / 2)}`)
        }
      }
    }
    if (budget >= 0 && tiles.size) {
      const notice = !gap ? '' : covered || pending ? 'Map incomplete' : 'Map unavailable'
      return { tiles, notice }
    }
    tiles.clear()
  }
  return { tiles, notice: 'Map unavailable' }
}

function Tile({ path, copies, report }: { path: string, copies: Placement[], report: Report }) {
  const [image, setImage] = useState<{ href: string, loaded: () => void, failed: () => void }>()
  useEffect(() => {
    const controller = new AbortController()
    let url: string | undefined

    // One deadline per attempt, including the body and SVG image decode.
    const deadline = setTimeout(unavailable, 5000)
    function loaded() {
      if (controller.signal.aborted) return
      clearTimeout(deadline)
      report(path, 'loaded')
    }
    function unavailable() {
      if (controller.signal.aborted) return
      clearTimeout(deadline)
      controller.abort()
      setImage(undefined)
      if (url) URL.revokeObjectURL(url)
      url = undefined
      report(path, 'failed')
    }
    async function load() {
      const response = await fetch(path, {
        mode: 'same-origin', redirect: 'error', credentials: 'omit',
        referrerPolicy: 'no-referrer', signal: controller.signal,
      })
      if (controller.signal.aborted) return
      if (!response.ok) return unavailable()
      const blob = await response.blob()
      if (blob.type !== 'image/png') return unavailable()
      if (controller.signal.aborted) return
      url = URL.createObjectURL(blob)
      setImage({ href: url, loaded, failed: unavailable })
    }
    // Skip transient tiles during pan and pinch. Missing tiles leave the base visible.
    const timer = setTimeout(() => { void load().catch(unavailable) }, 100)
    return () => {
      clearTimeout(timer)
      clearTimeout(deadline)
      controller.abort()
      report(path)
      if (url) URL.revokeObjectURL(url)
    }
  }, [path, report])
  return image && copies.map(({ x, y, size }, index) => (
    <image key={index} href={image.href} x={x} y={y} width={size} height={size}
      onLoad={image.loaded} onError={image.failed} />
  ))
}

export default function MapTiles({ onNotice, ...view }: View & { onNotice: (notice: string) => void }) {
  const [results, setResults] = useState(() => new Map<string, Result>())
  const report = useCallback<Report>((path, result) => {
    setResults(previous => {
      if (previous.get(path) === result) return previous
      const next = new Map(previous)
      if (result) next.set(path, result)
      else next.delete(path)
      return next
    })
  }, [])
  const enabled = import.meta.env.VITE_LOCAL_MAP_TILES === 'true'
  const { tiles, notice } = enabled ? visibleTiles(view, results) : { tiles: null, notice: '' }
  useLayoutEffect(() => { onNotice(notice) }, [notice, onNotice])
  return (
    <g aria-hidden="true" pointerEvents="none">
      <rect width={view.width} height={view.height} fill="#eef0ec" />
      {tiles && Array.from(tiles)
          .reverse() // Paint shared ancestors behind any higher-resolution siblings.
          .map(([path, copies]) => <Tile key={path} path={path} copies={copies} report={report} />)}
    </g>
  )
}
