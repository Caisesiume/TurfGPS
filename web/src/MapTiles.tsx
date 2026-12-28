import { useEffect, useState } from 'react'

type View = { centerX: number, centerY: number, scale: number, width: number, height: number }
type Placement = { x: number, y: number, size: number }

function visibleTiles({ centerX, centerY, scale, width, height }: View) {
  const tiles = new Map<string, Placement[]>()
  if (![centerX, centerY, scale, width, height].every(Number.isFinite)
    || scale <= 0 || width <= 0 || height <= 0 || centerY < 0 || centerY > 1) return tiles

  const left = (centerX % 1) * scale - width / 2
  const top = centerY * scale - height / 2
  // Prefer a complete lower-resolution background to a partial grid on large screens.
  const zoom = Math.min(18, Math.max(0, Math.round(Math.log2(scale / 256))))
  for (let z = zoom; z >= 0; z--) {
    const count = 2 ** z
    const size = scale / count
    const x0 = Math.floor(left / size)
    const x1 = Math.ceil((left + width) / size)
    const y0 = Math.max(0, Math.floor(top / size))
    const y1 = Math.min(count, Math.ceil((top + height) / size))
    if (y1 <= y0 || (x1 - x0) * (y1 - y0) > 32) continue
    for (let x = x0; x < x1; x++) {
      const wrapped = ((x % count) + count) % count
      for (let y = y0; y < y1; y++) {
        const path = `/tiles/${z}/${wrapped}/${y}.png`
        const copies = tiles.get(path) ?? []
        copies.push({ x: x * size - left, y: y * size - top, size })
        tiles.set(path, copies)
      }
    }
    break
  }
  return tiles
}

function Tile({ path, copies }: { path: string, copies: Placement[] }) {
  const [href, setHref] = useState<string>()
  useEffect(() => {
    const controller = new AbortController()
    let url: string | undefined
    async function load() {
      const response = await fetch(path, {
        mode: 'same-origin', redirect: 'error', credentials: 'omit',
        referrerPolicy: 'no-referrer', signal: controller.signal,
      })
      if (!response.ok) return
      const blob = await response.blob()
      if (controller.signal.aborted || blob.type !== 'image/png') return
      url = URL.createObjectURL(blob)
      setHref(url)
    }
    // Skip transient tiles during pan and pinch. Missing tiles leave the base visible.
    const timer = setTimeout(() => { void load().catch(() => {}) }, 100)
    return () => {
      clearTimeout(timer)
      controller.abort()
      if (url) URL.revokeObjectURL(url)
    }
  }, [path])
  return href && copies.map(({ x, y, size }, index) => (
    <image key={index} href={href} x={x} y={y} width={size} height={size}
      onError={() => setHref(undefined)} />
  ))
}

export default function MapTiles(view: View) {
  return (
    <g aria-hidden="true" pointerEvents="none">
      <rect width={view.width} height={view.height} fill="#eef0ec" />
      {import.meta.env.VITE_LOCAL_MAP_TILES === 'true' &&
        Array.from(visibleTiles(view), ([path, copies]) => <Tile key={path} path={path} copies={copies} />)}
    </g>
  )
}
