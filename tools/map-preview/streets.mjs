const widths = [1.7, 3.8, 7.5, 9, 12]
const entities = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&apos;' }
const escape = s => s.replace(/[&<>"']/g, c => entities[c])
const round = v => Math.round(v * 100) / 100

function rank(h) {
  if (/^(motorway|trunk|primary|secondary)(_link)?$/.test(h)) return 4
  if (/^tertiary(_link)?$/.test(h)) return 3
  if (['residential', 'living_street', 'unclassified', 'pedestrian'].includes(h)) return 2
  return h === 'service' ? 1 : 0
}

function paint(lines, z) {
  let svg = ''
  // Case all streets before filling them to keep intersections open.
  for (const [color, extra] of [['#fcfbf8', 0], ['#d6d3cb', 1.55], ['#ffffff', 0]]) {
    lines.forEach((paths, i) => {
      if (!paths.length || (i === 0) !== (color === '#fcfbf8')) return
      const w = round(widths[i] * 0.65 ** (16 - z) + extra)
      svg += `<path fill="none" stroke="${color}" stroke-width="${w}" stroke-linecap="round" stroke-linejoin="round" d="${paths.join('')}"/>`
    })
  }
  return svg
}

// OSM splits a street at changes of direction, bridge status and other tags.
function* chains(parts) {
  while (parts.length) {
    const points = parts.pop()
    for (let side = 0; side < 2; side++) {
      points.reverse()
      while (parts.length) {
        const end = String(points.at(-1))
        const i = parts.findIndex(p => String(p[0]) === end || String(p.at(-1)) === end)
        if (i < 0) break
        const [next] = parts.splice(i, 1)
        if (String(next[0]) !== end) next.reverse()
        points.push(...next.slice(1))
      }
    }
    yield points
  }
}

function labelStreets(names, width, height) {
  const candidates = []
  for (const [name, { priority, parts }] of names) {
    const size = priority >= 3 ? 12 : 11
    const length = size * (name.length * 0.56 + 1)
    for (const p of chains(parts)) {
      for (let i = 0; i < p.length - 1; i++) {
        const [u, v] = p[i]
        for (let j = i + 1; j < p.length; j++) {
          const dx = p[j][0] - u, dy = p[j][1] - v
          const span = Math.hypot(dx, dy)
          if (span < length) continue
          if (p.slice(i + 1, j).some(([x,y]) => Math.abs((x-u)*dy - (y-v)*dx) > 3*span)) break
          const x = round(u + dx/2), y = round(v + dy/2)
          const rx = 10 + Math.abs(dx/span)*length/2, ry = 10 + Math.abs(dy/span)*length/2
          if (x < rx || x > width-rx || y < ry || y > height-ry) continue
          const angle = round((Math.atan2(dy, dx)*180/Math.PI + 270) % 180 - 90)
          candidates.push({ name, priority, span, x, y, rx, ry, size, angle })
          break
        }
      }
    }
  }
  const placed = [], used = new Set()
  for (const c of candidates.sort((a,b) => b.priority-a.priority || b.span-a.span)) {
    if (used.has(c.name)) continue
    if (placed.some(k => Math.abs(c.x-k.x) < c.rx+k.rx+10 && Math.abs(c.y-k.y) < c.ry+k.ry+8)) continue
    placed.push(c)
    used.add(c.name)
  }
  return placed.map(({ x, y, angle, size, name }) =>
    `<text transform="translate(${x} ${y}) rotate(${angle})" text-anchor="middle" y="0.35em" font-family="Segoe UI, sans-serif" font-size="${size}" fill="#575854" stroke="#ffffff" stroke-width="2.7" stroke-linejoin="round" paint-order="stroke">${escape(name)}</text>`
  ).join('')
}

export function streets(elements, project, width, height, z) {
  // Include the widest stroke and its casing even when the centreline is outside.
  const margin = Math.max(8, Math.ceil((widths.at(-1) * 0.65 ** (16-z) + 1.55) / 2))
  const ground = widths.map(() => []), bridges = widths.map(() => [])
  const names = new Map()
  let green = '', buildings = '', plazas = ''
  for (const { type, geometry, tags: t = {} } of elements) {
    if (type !== 'way' || !geometry || geometry.length < 2 || (t.tunnel && t.tunnel !== 'no')) continue
    const h = t.highway
    const building = t.building && t.building !== 'no'
    const park = ['park', 'garden', 'playground'].includes(t.leisure) ||
      ['grass', 'forest', 'recreation_ground'].includes(t.landuse)
    if (!building && !park && !h) continue
    if (!geometry.every(p => Number.isFinite(p?.lon) && Number.isFinite(p?.lat))) continue
    const p = geometry.map(({ lon, lat }) => project([lon, lat]))
    if (!p.every(([x,y]) => Number.isFinite(x) && Number.isFinite(y))) continue
    if ([0,1].some(i => p.every(a => a[i] < -margin) || p.every(a => a[i] > [width,height][i]+margin))) continue
    const d = 'M' + p.map(([x,y]) => round(x) + ',' + round(y)).join('L')
    if (p.length >= 4 && String(p[0]) === String(p.at(-1))) {
      if (building) buildings += d + 'Z'
      else if (park) green += `<path fill="${t.leisure === 'playground' ? '#d9e8ca' : '#cbe2c0'}" d="${d}Z"/>`
      else if (h && t.area === 'yes') plazas += d + 'Z'
    }
    if (!h || t.area === 'yes' || ['construction', 'proposed'].includes(h)) continue
    const priority = rank(h)
    const layer = t.bridge && t.bridge !== 'no' ? bridges : ground
    layer[priority].push(d)
    if (priority < 2 || typeof t.name !== 'string') continue
    const name = t.name.replace(/[\x00-\x1f]/g, ' ').trim()
    if (!name) continue
    if (!names.has(name)) names.set(name, { priority, parts: [] })
    const group = names.get(name)
    group.priority = Math.max(group.priority, priority)
    group.parts.push(p)
  }
  const land = green + (plazas && `<path fill="#faf9f5" d="${plazas}"/>`) +
    (buildings && `<path fill="#dedbd4" d="${buildings}"/>`)
  return { land, roads: paint(ground, z) + paint(bridges, z), labels: labelStreets(names, width, height) }
}
