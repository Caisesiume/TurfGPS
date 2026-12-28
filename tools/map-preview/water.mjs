const waterways = new Set(['river', 'canal', 'stream', 'drain', 'ditch'])

const underground = tags => tags.tunnel && tags.tunnel !== 'no'

function isArea(tags) {
  return tags.natural === 'water' || tags.waterway === 'riverbank' ||
    ['lake', 'pond', 'reservoir'].includes(tags.water) ||
    ['reservoir', 'basin'].includes(tags.landuse)
}

function points({ geometry }) {
  if (!Array.isArray(geometry) || !geometry.every(p => Number.isFinite(p?.lon) && Number.isFinite(p?.lat))) return []
  return geometry.map(p => [p.lon, p.lat])
}

const same = (a, b) => a[0] === b[0] && a[1] === b[1]

function rings(members) {
  const parts = members.map(points)
  if (parts.some(part => part.length < 2)) return null
  const result = []
  while (parts.length) {
    const ring = parts.shift()
    while (!same(ring[0], ring.at(-1))) {
      const end = ring.at(-1)
      const i = parts.findIndex(p => same(end, p[0]) || same(end, p.at(-1)))
      if (i < 0) return null
      const [next] = parts.splice(i, 1)
      if (!same(end, next[0])) next.reverse()
      ring.push(...next.slice(1))
    }
    if (ring.length < 4) return null
    result.push(ring)
  }
  return result
}

// Count crossings of the ray east from an island vertex.
function contains(ring, [x, y]) {
  let inside = false
  for (let i = 1; i < ring.length; i++) {
    const [a, b] = ring[i - 1]
    const [c, d] = ring[i]
    if ((b > y) !== (d > y) && x < a + (c - a) * (y - b) / (d - b)) inside = !inside
  }
  return inside
}

function polygons(members) {
  const outer = rings(members.filter(m => !m.role || m.role === 'outer'))
  const inner = rings(members.filter(m => m.role === 'inner'))
  if (!outer?.length || !inner) return null
  const areas = outer.map(ring => [ring])
  for (const hole of inner) {
    const area = areas.find(([ring]) => contains(ring, hole[0]))
    if (!area) return null
    area.push(hole)
  }
  return areas
}

export function waterFeatures(elements) {
  const areas = [], lines = []
  let skipped = 0
  const outerRefs = new Set()
  for (const { type, tags = {}, members = [] } of elements) {
    if (type !== 'relation' || tags.type !== 'multipolygon' || underground(tags) || !isArea(tags)) continue
    const ways = members.filter(m => m.type === 'way')
    // A separately returned outer way would paint over the islands.
    for (const m of ways) {
      if (m.ref != null && (!m.role || m.role === 'outer')) outerRefs.add(m.ref)
    }
    const shape = polygons(ways)
    if (shape) areas.push(...shape)
    else skipped++
  }
  for (const way of elements) {
    const { type, tags = {} } = way
    if (type !== 'way' || underground(tags)) continue
    if (isArea(tags)) {
      if (outerRefs.has(way.id)) continue
      const shape = rings([way])
      if (shape) areas.push(shape)
      else skipped++
    } else if (waterways.has(tags.waterway)) {
      const path = points(way)
      if (path.length >= 2) lines.push({ kind: tags.waterway, points: path })
      else skipped++
    }
  }
  return { areas, lines, skipped }
}
