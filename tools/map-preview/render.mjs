import { readFileSync, mkdirSync } from 'node:fs'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { Resvg } from '@resvg/resvg-js'
import { PNG } from 'pngjs'
import { waterFeatures } from './water.mjs'
import { streets } from './streets.mjs'

// A bounded preview, never a request to a remote tile server.
const size = 256
const waterBlue = '#a3d6ec'

function mapFrame(z) {
  const scale = 2 ** z
  const xy = ([lon, lat]) => [
    (lon + 180) / 360 * scale,
    (1 - Math.asinh(Math.tan(lat * Math.PI / 180)) / Math.PI) / 2 * scale,
  ]
  const [x, y] = xy([11.95, 57.712]).map(Math.floor)
  const [endX, endY] = xy([11.985, 57.698]).map(Math.ceil)
  const project = point => {
    const [u, v] = xy(point)
    return [(u - x) * size, (v - y) * size]
  }
  return { z, x, y, width: (endX - x) * size, height: (endY - y) * size, project }
}

export const frames = [13, 14, 15, 16, 17, 18].map(mapFrame)

export function* renderTiles(elements, water, { x, y, project, width, height, z }) {
  if (water.skipped || !(water.areas.length || water.lines.length)) {
    throw new Error('Missing or incomplete water geometry. Use the full preview query with out geom.')
  }
  const { land, roads, labels } = streets(elements, project, width, height, z)
  const path = points => 'M' + points.map(p => project(p).map(v => v.toFixed(2)).join(',')).join('L')
  const areas = water.areas.map(rings =>
    `<path fill="${waterBlue}" fill-rule="evenodd" d="${rings.map(r => path(r) + 'Z').join('')}"/>`
  ).join('')
  const widths = { river: 6, canal: 4, stream: 2, drain: 1, ditch: 1 }
  const lines = water.lines.map(({ kind, points }) =>
    `<path d="${path(points)}" stroke-width="${Math.max(1, widths[kind] * 0.65 ** (16-z))}"/>`
  ).join('')
  const layers = `
    ${land}${areas}
    <g fill="none" stroke="${waterBlue}" stroke-linejoin="round" stroke-linecap="round">${lines}</g>
    ${roads}${labels}
  `
  // Place labels once for the entire zoom. Rasterize close views in strips
  // with overlap so antialiasing and strokes survive the cut between rows.
  const step = z > 16 ? 4 * size : height
  const pad = step < height ? 32 : 0
  for (let top = 0; top < height; top += step) {
    const h = Math.min(step, height - top) + 2 * pad
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${h}"
      viewBox="0 ${top - pad} ${width} ${h}">${layers}</svg>`
    const raster = new Resvg(svg, { background: '#f0eee8' }).render()
    yield* tiles(raster, x, y + top / size, pad)
  }
}

function* tiles(raster, x, y, pad) {
  const data = raster.pixels
  for (let u = 0; u < raster.width; u += size) {
    for (let v = 0; v < raster.height - 2 * pad; v += size) {
      const tile = new PNG({ width: size, height: size })
      PNG.bitblt({ data, width: raster.width, height: raster.height }, tile, u, v + pad, size, size, 0, 0)
      yield { x: x + u / size, y: y + v / size, png: PNG.sync.write(tile) }
    }
  }
}

if (import.meta.main) {
  const [, , source, output] = process.argv
  if (!source || !output) throw new Error('Usage: node render.mjs goteborg.json tiles')
  const { elements, remark } = JSON.parse(readFileSync(source, 'utf8'))
  if (remark || !Array.isArray(elements)) throw new Error('Incomplete Overpass response')
  const water = waterFeatures(elements)
  console.log(`${water.areas.length} water polygons, ${water.lines.length} waterways`)
  for (const frame of frames) {
    const { z, width, height } = frame
    for (const tile of renderTiles(elements, water, frame)) {
      const dir = join(output, String(z), String(tile.x))
      mkdirSync(dir, { recursive: true })
      await writeFile(join(dir, tile.y + '.png'), tile.png)
    }
    console.log(`Zoom ${z} • ${width * height / size ** 2} tiles`)
  }
}
