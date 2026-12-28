import { readFileSync, mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { Resvg } from '@resvg/resvg-js'
import { PNG } from 'pngjs'
import { waterFeatures } from './water.mjs'
import { streets } from './streets.mjs'

// A bounded preview, never a request to a remote tile server. Render one
// continuous image per zoom so riverbanks and road labels span tile edges.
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
  return { x, y, width: (endX - x) * size, height: (endY - y) * size, project }
}

export function render(elements, water, project, width, height, z) {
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
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}">
    ${land}${areas}
    <g fill="none" stroke="${waterBlue}" stroke-linejoin="round" stroke-linecap="round">${lines}</g>
    ${roads}${labels}
  </svg>`
  return new Resvg(svg, { background: '#f0eee8' }).render()
}

export function* tiles(raster, x, y) {
  const data = raster.pixels
  for (let u = 0; u < raster.width; u += size) {
    for (let v = 0; v < raster.height; v += size) {
      const tile = new PNG({ width: size, height: size })
      PNG.bitblt({ data, width: raster.width, height: raster.height }, tile, u, v, size, size, 0, 0)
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
  for (let z = 13; z <= 16; z++) {
    const { x, y, width, height, project } = mapFrame(z)
    const raster = render(elements, water, project, width, height, z)
    for (const tile of tiles(raster, x, y)) {
      const dir = join(output, String(z), String(tile.x))
      mkdirSync(dir, { recursive: true })
      writeFileSync(join(dir, tile.y + '.png'), tile.png)
    }
    console.log(`Zoom ${z} • ${width * height / size ** 2} tiles`)
  }
}
