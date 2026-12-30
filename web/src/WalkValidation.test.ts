import { expect, test } from 'vitest'
import { parse } from './StopReview'

const stop = { latitude: 57, longitude: 11 }
const bend = { latitude: 57.001, longitude: 11 }
const target = { latitude: 57.001, longitude: 11.001 }
const zone = { id: 1, name: 'One', ...target, stop }
const walk = { outbound: [stop, bend, target], return: [target, bend, stop] }

function report(zones: unknown[]) {
  const visit = { zone: 1, notices: [], additionalZones: zones.length === 2 ? [2] : [] }
  const map = { legs: [{ shape: [bend, stop] }], zones }
  return JSON.stringify({
    routes: [[visit]], candidateLimitNotice: '',
    routeInfo: [{ stretch: false, zoneDataStale: false, map }],
  })
}

test('only service maps can supply checked walks and older maps need no walk', () => {
  const text = report([{ ...zone, walk }])
  expect(parse(text, 'service').routeInfo?.[0]?.map?.zones[0]).toEqual({ ...zone, walk })
  expect(parse(text).routeInfo?.[0]?.map?.zones[0]?.walk).toBeUndefined()
  expect(parse(report([zone]), 'service').routeInfo?.[0]?.map?.zones).toEqual([zone])
})

test('requires two exact reversed traces anchored at this stop and target', () => {
  for (const invalid of [
    null, {}, { outbound: walk.outbound }, { ...walk, checked: true },
    { outbound: [], return: [] }, { outbound: [stop], return: [stop] },
    { ...walk, return: [target, stop] }, { ...walk, outbound: walk.return },
    { ...walk, return: [target, { ...bend, longitude: 11.000001 }, stop] },
    ...[stop, null, { ...bend, latitude: 91 }, { ...bend, longitude: -181 },
      { ...bend, latitude: '57' }, { ...bend, extra: true },
    ].map(p => ({ outbound: [stop, p, target], return: [target, p, stop] })),
    ...(['outbound', 'return'] as const).map(key => ({
      ...walk, [key]: walk[key].map((p, i) => i === 1 ? { ...p, extra: true } : p),
    })),
  ]) expect(() => parse(report([{ ...zone, walk: invalid }]), 'service')).toThrow()
  for (const change of [{ stop: bend }, { longitude: 11.00100001 }]) {
    expect(() => parse(report([{ ...zone, walk, ...change }]), 'service')).toThrow()
  }
})

test('rejects a walk on either member of a shared visit', () => {
  const second = { ...zone, id: 2 }
  for (const zones of [[{ ...zone, walk }, second], [zone, { ...second, walk }]]) {
    expect(() => parse(report(zones), 'service')).toThrow()
  }
})
