import assert from 'node:assert/strict'
import test from 'node:test'
import { waterFeatures } from './water.mjs'

const way = (tags, points) => ({ type: 'way', tags, geometry: points.map(([lon, lat]) => ({ lon, lat })) })
const member = (role, points) => ({ ...way({}, points), role })
const water = { natural: 'water' }
const lake = [[11, 57], [12, 57], [12, 58], [11, 58], [11, 57]]
const island = [[11.2, 57.2], [11.4, 57.2], [11.4, 57.4], [11.2, 57.2]]
const other = lake.map(([x, y]) => [x + 2, y])
const relation = members => ({ type: 'relation', tags: { ...water, type: 'multipolygon' }, members })

test('keeps named and unnamed water areas in lon/lat order', () => {
  for (const tags of [water, { ...water, water: 'lake', name: 'Sjö' }, { water: 'pond' },
    { water: 'reservoir' }, { landuse: 'reservoir' }, { landuse: 'basin' }, { waterway: 'riverbank' }]) {
    assert.deepEqual(waterFeatures([way(tags, lake)]), { areas: [[lake]], lines: [], skipped: 0 })
  }
})

test('joins unordered reversed fragments and assigns each island to its outer', () => {
  const shape = relation([
    member('outer', other), member('inner', island.slice(0, 2)),
    member('outer', lake.slice(0, 2)), member('outer', lake.slice(2).reverse()),
    member('inner', island.slice(1).reverse()), member('outer', lake.slice(1, 3).reverse()),
  ])
  assert.deepEqual(waterFeatures([shape]), { areas: [[other], [lake, island]], lines: [], skipped: 0 })
})

test('counts incomplete areas once, never closes gaps or draws coastlines', () => {
  const clipped = way(water, lake)
  clipped.geometry[2] = null
  assert.deepEqual(waterFeatures([
    clipped, way(water, lake.slice(1)), way({ natural: 'coastline' }, lake),
    relation([member('outer', lake), member('inner', island.slice(1))]),
    relation([member('outer', lake), member('inner', other)]),
    { type: 'node', tags: water },
  ]), { areas: [], lines: [], skipped: 4 })
})

test('a valid ditch cannot mask an incomplete river or canal', () => {
  const river = way({ waterway: 'river' }, lake.slice(0, 3))
  river.geometry[1] = null
  const points = lake.slice(0, 2)
  assert.deepEqual(waterFeatures([
    river, way({ waterway: 'canal' }, [lake[0]]), way({ waterway: 'ditch' }, points),
  ]), { areas: [], lines: [{ kind: 'ditch', points }], skipped: 2 })
})

test('keeps surface waterways only', () => {
  const points = lake.slice(0, 2)
  const kinds = ['river', 'canal', 'stream', 'drain', 'ditch']
  assert.deepEqual(waterFeatures([
    ...kinds.map(waterway => way({ waterway, tunnel: 'no' }, points)),
    way({ waterway: 'stream', tunnel: 'culvert' }, points),
    way({ waterway: 'canal', tunnel: 'yes' }, points),
    way({ waterway: 'weir' }, points),
  ]), { areas: [], lines: kinds.map(kind => ({ kind, points })), skipped: 0 })
})

test('does not refill islands with a separately returned outer or include tunneled areas', () => {
  const shape = relation([{ ...member('outer', lake), ref: 42 }, member('inner', island)])
  const tunnel = relation([member('outer', other)])
  tunnel.tags.tunnel = 'yes'
  assert.deepEqual(waterFeatures([{ ...way(water, lake), id: 42 }, shape, tunnel]),
    { areas: [[lake, island]], lines: [], skipped: 0 })
})
