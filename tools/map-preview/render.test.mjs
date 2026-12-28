import test from 'node:test'
import assert from 'node:assert/strict'
import { PNG } from 'pngjs'
import { render, tiles } from './render.mjs'

const project = p => p
const square = (a, b) => [[a,a],[b,a],[b,b],[a,b],[a,a]]
const water = { areas: [[square(10, 500), square(40, 100)]], lines: [], skipped: 0 }
const geometry = points => points.map(([lon,lat]) => ({ lon, lat }))

test('water continues across adjacent tiles, with land in the hole and a bridge above', () => {
  const elements = [{type:'way', tags:{highway:'residential', bridge:'yes'}, geometry:geometry([[0,140],[512,140]])}]
  const raster = render(elements, water, project, 512, 512, 16)
  const images = [...tiles(raster, 31, 47)]
  assert.deepEqual(images.map(t => [t.x,t.y]), [[31,47],[31,48],[32,47],[32,48]])
  const [west,,east] = images.map(t => PNG.sync.read(t.png))
  const rgb = (tile,x,y) => tile.data.subarray(4*(256*y+x),4*(256*y+x)+3).toString('hex')
  assert.equal(rgb(west,255,190),'a3d6ec')
  assert.equal(rgb(east,0,190),'a3d6ec')
  assert.equal(rgb(west,60,60),rgb(west,0,0))
  assert.notEqual(rgb(west,60,60),'a3d6ec')
  assert.notEqual(rgb(west,180,140),'a3d6ec')
})

test('incomplete or absent water does not silently produce a dry preview', () => {
  assert.throws(() => render([], { ...water, skipped: 1 }, project, 256, 256, 16), /water/)
  assert.throws(() => render([], { ...water, areas: [] }, project, 256, 256, 16), /water/)
})
