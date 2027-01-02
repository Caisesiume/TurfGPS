import test from 'node:test'
import assert from 'node:assert/strict'
import { PNG } from 'pngjs'
import { frames, renderTiles } from './render.mjs'

const project = p => p
const square = (a, b) => [[a,a],[b,a],[b,b],[a,b],[a,a]]
const water = { areas: [[square(10, 500), square(40, 100)]], lines: [], skipped: 0 }
const geometry = points => points.map(([lon,lat]) => ({ lon, lat }))

test('water continues across adjacent tiles, with land in the hole and a bridge above', () => {
  const elements = [{type:'way', tags:{highway:'residential', bridge:'yes'}, geometry:geometry([[0,140],[512,140]])}]
  const images = [...renderTiles(elements, water, { x:31, y:47, project, width:512, height:512, z:16 })]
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
  assert.throws(() => renderTiles([], { ...water, skipped: 1 }, frames[3]).next(), /water/)
  assert.throws(() => renderTiles([], { ...water, areas: [] }, frames[3]).next(), /water/)
})

test('native XYZ frames cover the same city bounds at every zoom', () => {
  assert.deepEqual(frames.map(({ z, x, y, width, height }) =>
    [z, x, y, width/256, height/256]), [
    [13, 4367, 2479, 2, 2],
    [14, 8735, 4959, 3, 2],
    [15, 17471, 9918, 4, 4],
    [16, 34943, 19837, 7, 6],
    [17, 69886, 39674, 14, 11],
    [18, 139773, 79349, 27, 20],
  ])
  for (const { z, x, y, width, height, project } of frames) {
    const [u,v] = project([11.97,57.705])
    assert.ok(Math.abs((x*256+u)*2**(18-z) - (139788*256+73.728)) < 0.001)
    assert.ok(Math.abs((y*256+v)*2**(18-z) - (79358*256+214.468)) < 0.001)
    const [left,top] = project([11.95,57.712])
    const [right,bottom] = project([11.985,57.698])
    for (const margin of [left,top,width-right,height-bottom]) assert.ok(margin >= 0 && margin < 256)
  }
})

test('close zooms resolve a narrow water gap across a tile seam between two bridges', () => {
  for (const z of [17,18]) {
    const elements = [-1,1].map(side => {
      const y = 128 + side * 8 * 2**(z-17)
      return { type:'way', tags:{highway:'residential', bridge:'yes'}, geometry:geometry([[0,y],[512,y]]) }
    })
    const frame = { x:0, y:0, project, width:512, height:256, z }
    const [west,east] = [...renderTiles(elements, water, frame)].map(t => PNG.sync.read(t.png))
    for (const [image,x] of [[west,255],[east,0]]) {
      const pixel = y => image.data.readUInt32BE(4*(256*y+x))
      assert.equal(pixel(128),0xa3d6ecff)
      for (const side of [-1,1]) assert.equal(pixel(128 + side * 8 * 2**(z-17)),0xffffffff)
    }
    assert.equal(west.data.readUInt32BE(4*(256*60+60)),0xf0eee8ff)
  }
})

test('a label, bridge and water crossing a strip boundary match an uninterrupted render', () => {
  function scene(offset, height) {
    const frame = { x:7, y:9, project:([x,y]) => [x,y+offset], width:256, height, z:18 }
    const river = { areas:[], lines:[{kind:'river', points:[[0,220],[256,292]]}] }
    const bridge = { type:'way', tags:{highway:'primary',bridge:'yes',name:'Bron'},
      geometry:geometry([[128,0],[128,512]]) }
    return [...renderTiles([bridge],river,frame)]
  }
  const split = scene(768,1280)
  assert.deepEqual(split.map(t => [t.x,t.y]), [[7,9],[7,10],[7,11],[7,12],[7,13]])
  const whole = scene(0,512)
  for (const i of [0,1]) assert.ok(split[i+3].png.equals(whole[i].png))
})
