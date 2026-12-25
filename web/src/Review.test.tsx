import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import App from './App'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function open(text: string) {
  const file = new File([text], 'review.json')
  fireEvent.change(screen.getByLabelText('Open stop notices'), { target: { files: [file] } })
}

const approach = 'The final approach is unmapped, so the estimate is uncertain.'
const profile = 'The elevation profile is incomplete, so the estimate is uncertain.'
const result = {
  routes: [
    [{ zone: 7, notices: [approach, profile] }, { zone: 8, notices: [] }],
    [{ zone: 7, notices: [profile] }],
  ],
  candidateLimitNotice: '',
}

test('marks only stretch routes before and after selection', async () => {
  vi.stubGlobal('fetch', async () => new Response('ok'))
  render(<App />)
  open(JSON.stringify({ ...result, routeInfo: [{ stretch: false }, { stretch: true }] }))
  const message = 'Stretch route exceeds your additional-time limit.'
  await screen.findByRole('option', { name: '2 — Stretch route' })
  expect(screen.queryByText(message)).toBeNull()
  fireEvent.change(screen.getByLabelText('Route'), { target: { value: '1' } })
  screen.getByText(message)
  fireEvent.change(screen.getByLabelText('Route'), { target: { value: '0' } })
  expect(screen.queryByText(message)).toBeNull()
  open(JSON.stringify({ ...result, routes: [[]], routeInfo: [{ stretch: true }] }))
  await screen.findByText(message)
  open(JSON.stringify(result))
  await screen.findByText('Time-limit status unavailable in this report.')
  expect(screen.queryByText(message)).toBeNull()
})

test('explains only added captures or a new combination, in visit order', async () => {
  vi.stubGlobal('fetch', async () => new Response('ok'))
  render(<App />)
  const visit = (zone: number, ...additionalZones: number[]) => ({ zone, additionalZones, notices: [] })
  open(JSON.stringify({
    routes: [[visit(7)], [visit(8)], [visit(7, 10, 9)], [visit(8, 7)], [visit(7, 11)]],
    routeInfo: [
      { stretch: false }, { stretch: false },
      { stretch: true, gain: [10, 9] },
      { stretch: true, gain: [8, 7] },
      { stretch: true, gain: [11] },
    ],
    candidateLimitNotice: '',
  }))
  const route = await screen.findByLabelText('Route')
  fireEvent.change(route, { target: { value: '2' } })
  screen.getByText('The extra time adds zones 10 and 9.')
  fireEvent.change(route, { target: { value: '3' } })
  screen.getByText('The extra time lets you capture zones 8 and 7 together.')
  fireEvent.change(route, { target: { value: '4' } })
  screen.getByText('The extra time adds zone 11.')
  fireEvent.change(route, { target: { value: '0' } })
  expect(screen.queryByText(/The extra time/)).toBeNull()
})

test.each([
  { routeInfo: [] },
  { routeInfo: [{ stretch: false }, { stretch: true, gain: [999] }] },
  { routeInfo: [{ stretch: false }, { stretch: true, gain: [7] }] },
  { routeInfo: [{ stretch: false, gain: [7] }, { stretch: true }] },
  { routeInfo: [{ stretch: true }] },
  { routeInfo: [{ stretch: false }, { stretch: 'false' }] },
])('rejects mismatched stretch data %#', async ({ routeInfo }) => {
  vi.stubGlobal('fetch', async () => new Response('ok'))
  render(<App />)
  open(JSON.stringify({ ...result, routeInfo }))
  await screen.findByRole('alert')
})

test('service-road warning stays with its stop when navigating shared visits', async () => {
  vi.stubGlobal('fetch', async () => new Response('ok'))
  render(<App />)
  const warning = 'We’re unsure whether you can stop here.'
  const service = { zone: 7, additionalZones: [8], notices: [warning] }
  open(JSON.stringify({ ...result, routes: [[service, { zone: 9, notices: [] }]] }))
  await screen.findByText('Zones 7, 8')
  screen.getByText(warning)
  fireEvent.click(screen.getByRole('button', { name: 'Next stop' }))
  screen.getByText('Zone 9')
  expect(screen.queryByText(warning)).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Previous stop' }))
  screen.getByText(warning)
})

test('one shared walk lists all its captures as one stop', async () => {
  vi.stubGlobal('fetch', async () => new Response('ok'))
  render(<App />)
  const shared = { zone: 7, additionalZones: [8, 9], notices: [approach] }
  open(JSON.stringify({ ...result, routes: [[shared]] }))
  await screen.findByText('Zones 7, 8, 9')
  screen.getByText('Stop 1 of 1')
  screen.getByText(approach)
  open(JSON.stringify({ ...result, routes: [[{ ...shared, additionalZones: [7] }]] }))
  await screen.findByRole('alert')
})

test('disclosures follow the selected route and visit, even for the same zone', async () => {
  const fetch = vi.fn(async () => new Response('ok'))
  vi.stubGlobal('fetch', fetch)
  render(<App />)
  open(JSON.stringify(result))
  await screen.findByText(approach)
  screen.getByText(profile)
  fireEvent.click(screen.getByText('Next stop'))
  screen.getByText('Zone 8')
  expect(screen.queryByText(approach)).toBeNull()
  expect(screen.queryByText(profile)).toBeNull()
  fireEvent.change(screen.getByLabelText('Route'), { target: { value: '1' } })
  screen.getByText('Zone 7')
  screen.getByText(profile)
  expect(screen.queryByText(approach)).toBeNull()
  open('{"routes":[[{"zone":8,"notices":[" "]}]],"candidateLimitNotice":""}')
  await screen.findByRole('alert')
  expect(screen.queryByText(profile)).toBeNull()
  expect(fetch).toHaveBeenCalledTimes(1)
})

test('shows supplied journey disclosure once across routes and clears it on a new report', async () => {
  vi.stubGlobal('fetch', async () => new Response('ok'))
  render(<App />)
  const notice = 'Candidate limit affected the search'
  open(JSON.stringify({ ...result, candidateLimitNotice: notice }))
  await screen.findByText(notice)
  fireEvent.change(screen.getByLabelText('Route'), { target: { value: '1' } })
  expect(screen.getAllByText(notice)).toHaveLength(1)
  screen.getByText(profile)
  open(JSON.stringify(result))
  await screen.findByText(approach)
  expect(screen.queryByText(notice)).toBeNull()
})

test.each(['  ', 'limit 42', 'limit ٣', null])('rejects invalid limit disclosure %s', async notice => {
  vi.stubGlobal('fetch', async () => new Response('ok'))
  render(<App />)
  open(JSON.stringify({ ...result, candidateLimitNotice: notice }))
  await screen.findByRole('alert')
  expect(screen.queryByText(approach)).toBeNull()
})
