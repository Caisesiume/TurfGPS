import { afterEach, expect, test, vi } from 'vitest'
import { fetchRecommendations } from './api'

afterEach(() => { vi.unstubAllGlobals() })

const trip = { origin: { latitude: 1, longitude: 2 }, destination: { latitude: 3, longitude: 4 } }
const order = [9, 8, 13, 15, 21, 16, 6, 3, 14, 22, 23]
const signal = new AbortController().signal

test('keeps preferences and optional walking limits local to each request', async () => {
  const request = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(async () => new Response(null, { status: 503 }))
  vi.stubGlobal('fetch', request)
  const options = { attribute_order: order, max_walk_metres: 0, max_gain_metres: 12.5, max_gradient: 0.08 }
  const first = await fetchRecommendations({ ...trip, ...options }, '1', signal)
  expect(first.error).not.toMatch(/sample/i)
  await fetchRecommendations(trip, '2', signal)
  expect(request.mock.calls.map(([, init]) => JSON.parse(String(init.body)))).toEqual([
    { ...trip, ...options, additional_time_seconds: 60 },
    { ...trip, additional_time_seconds: 120 },
  ])
})

test('rejects invalid permutations and limits before sending', async () => {
  const request = vi.fn(async () => Response.json({}))
  vi.stubGlobal('fetch', request)
  for (const invalid of [
    { attribute_order: [] }, { attribute_order: order.slice(1) }, { attribute_order: [...order, 8] },
    { attribute_order: [8, ...order.slice(1)] }, { attribute_order: [10, ...order.slice(1)] },
    { max_gradient: NaN }, { max_gain_metres: Infinity }, { max_walk_metres: -1 },
  ]) {
    expect((await fetchRecommendations({ ...trip, ...invalid }, '1', signal)).error).toBeTruthy()
  }
  expect(request).not.toHaveBeenCalled()
})

test('sends only confirmed points together with recommendation preferences', async () => {
  const request = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(async () => Response.json({}))
  vi.stubGlobal('fetch', request)
  const at = { latitude: 2, longitude: 3 }
  const stop = { after: 1, at, accessConfirmedAt: at }
  const options = { ...trip, intermediates: [at], attribute_order: order, max_walk_metres: 0, max_gradient: 0.1, max_gain_metres: 5 }
  expect(await fetchRecommendations({ ...options, placements: [stop] }, '1.25', signal)).toEqual({ text: '{}' })
  expect(JSON.parse(String(request.mock.calls[0]![1].body))).toEqual({
    ...options, placed_stops: [{ after: 1, at, access_confirmed_at: at }], additional_time_seconds: 75,
  })
  for (const invalid of [{ ...stop, zone: 7 }, { ...stop, after: 2 }, { ...stop, at: trip.origin }]) {
    await expect(fetchRecommendations({ ...options, placements: [invalid] }, '1', signal)).rejects.toThrow()
  }
  expect(request).toHaveBeenCalledTimes(1)
})
