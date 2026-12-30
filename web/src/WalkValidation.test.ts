import { expect, test } from 'vitest'
import { parse } from './StopReview'

const stop = { latitude: 57, longitude: 11 }
const bend = { latitude: 57.001, longitude: 11 }
const target = { latitude: 57.001, longitude: 11.001 }
const zone = { id: 1, name: 'One', ...target, stop }
const walk = { outbound: [stop, bend, target], return: [target, bend, stop] }

function report(zones: unknown[]) {
  const visit = { zone: 1, notices: [], additionalZones: zones.slice(1).map((_, i) => i + 2) }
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

test('rejects a walk on only one member of a shared visit', () => {
  const second = { ...zone, id: 2 }
  for (const zones of [[{ ...zone, walk }, second], [zone, { ...second, walk }]]) {
    expect(() => parse(report(zones), 'service')).toThrow()
  }
})

test('requires a strict chain of checked walks in visit order', () => {
  function member(id: number, outbound: typeof stop[]) {
    return { id, name: String(id), stop: outbound[0]!, ...outbound.at(-1)!,
      walk: { outbound, return: [...outbound].reverse() } }
  }
  const first = member(1, [stop, bend])
  const middle = member(2, walk.outbound)
  const end = { ...target, latitude: 57.002 }
  const last = member(3, [...walk.outbound, end])
  const zones = [first, middle, last]
  expect(parse(report(zones), 'service').routeInfo?.[0]?.map?.zones).toEqual(zones)
  for (const invalid of [
    [first, { ...middle, walk: undefined }, last],
    [first, member(2, [stop, bend])],
    [first, member(2, [stop, target, bend, end])],
    [first, middle, member(3, [stop, bend, end])],
    [first, member(2, [end, bend, target])],
    [member(1, walk.outbound), member(2, [stop, bend])],
    [first, { ...middle, walk: { ...walk, return: [target, stop] } }, last],
  ]) expect(() => parse(report(invalid), 'service')).toThrow()
})
