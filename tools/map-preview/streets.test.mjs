import test from 'node:test'
import assert from 'node:assert/strict'
import { streets } from './streets.mjs'

const way = (tags, points) => ({ type: 'way', tags, geometry: points.map(([lon, lat]) => ({ lon, lat })) })
const draw = (elements, z = 16) => streets(elements, p => p, 256, 256, z)
const street = { highway: 'residential', name: 'Stora Nygatan' }

test('closed land below water, bridge casing above ordinary roads, no tunnel or water paths', () => {
  const ring = [[0,0],[50,0],[50,50],[0,0]]
  const { land, roads, labels } = draw([
    way({ building: 'yes' }, ring), way({ leisure: 'garden' }, ring),
    way({ natural: 'water' }, ring), way({ landuse: 'grass' }, ring.slice(1)),
    way({ ...street, bridge: 'yes' }, [[-10,80],[270,80]]),
    way({ highway: 'primary' }, [[80,0],[80,256]])
  ])
  assert.match(land, /#cbe2c0.*#dedbd4/)
  assert.equal(land.match(/Z/g).length, 2)
  assert.ok(roads.lastIndexOf('#d6d3cb') > roads.indexOf('#ffffff'))
  assert.match(roads, /M-10,80/)
  assert.match(labels, /Stora Nygatan/)
  for (const tunnel of ['yes', 'building_passage']) {
    assert.deepEqual(draw([way({ ...street, tunnel }, [[0,80],[256,80]])]), draw([]))
  }
})

test('one upright escaped label on reversed short ways, suppress overlaps and offscreen names', () => {
  const tags = { highway: 'primary', name: 'Å<&>"\'' }
  const elements = [
    way(tags, [[130,80],[90,80]]), way(tags, [[130,80],[170,80]]),
    way(street, [[30,81],[230,81]]), way(street, [[0,300],[256,300]])
  ]
  for (const z of [13,14,15,16,17,18]) {
    const { labels } = draw(elements, z)
    assert.equal(labels.match(/<text /g)?.length, 1)
    assert.match(labels, /rotate\(0\).*Å&lt;&amp;&gt;&quot;&apos;/)
  }
  assert.notEqual(draw(elements, 13).roads, draw(elements).roads)
})

test('skip broken geometry without joining gaps or mistaking closed roads for land', () => {
  const ring = [[10,10],[100,10],[100,100],[10,10]]
  const broken = way(street, ring)
  broken.geometry[1] = null
  assert.deepEqual(draw([broken, way({ highway: 'construction' }, ring)]), draw([]))
  const circle = draw([way({ highway: 'service', tunnel: 'no' }, ring)])
  assert.equal(circle.land, '')
  assert.match(circle.roads, /M10,10/)
  const square = draw([way({ ...street, area: 'yes' }, ring)])
  assert.match(square.land, /#faf9f5/)
  assert.equal(square.roads + square.labels, '')
})

test('a wide street just beyond the frame still paints its visible edge at z18', () => {
  const edge = way({highway:'primary'}, [[-12,0],[-12,256]])
  assert.match(draw([edge],18).roads, /M-12,0/)
  assert.equal(draw([edge],16).roads, '')
})
