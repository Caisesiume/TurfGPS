import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import App from './App'
import LiveJourney from './LiveJourney'
import SampleJourney from './SampleJourney'
import { apiBaseUrl } from './api'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const report = {
  routes: [[{ zone: 7, notices: ['Check the approach.'] }]],
  routeInfo: [{ stretch: false, zoneDataStale: false, additionalTimeSeconds: '90' }],
  candidateLimitNotice: '',
}

async function setup(reply: () => Promise<Response>, withSample = false) {
  const post = vi.fn<(options: RequestInit) => Promise<Response>>(reply)
  vi.stubGlobal('fetch', async (url: string, init: RequestInit) =>
    url === `${apiBaseUrl}/recommendations` && init.method === 'POST' ? post(init) : new Response('Ready'))
  if (withSample) render(<><LiveJourney /><SampleJourney /></>)
  else {
    render(<App />)
    await screen.findByText('Ready')
  }
  const view = within(screen.getByRole('region', { name: 'Real journey' }))
  const edit = (name: string, value: string) => fireEvent.change(view.getByLabelText(name), { target: { value } })
  const rank = () => fireEvent.click(view.getByLabelText('Use my attribute order'))
  const submit = () => fireEvent.click(view.getByRole('button', { name: 'Plan journey' }))
  edit('Origin latitude', '-1,25')
  edit('Origin longitude', '0')
  edit('Destination latitude', '3')
  edit('Destination longitude', '-4')
  edit('Extra time in minutes', '1.500000000000000001')
  return { post, view, edit, rank, submit }
}

test('requires a chosen order and sends exact minutes and optional limits only on submit', async () => {
  const { post, view, edit, rank, submit } = await setup(async () => Response.json(report))
  submit()
  expect(view.getByRole('alert').textContent).toMatch(/attribute order/i)
  rank()
  edit('Rank for Holy', '1')
  edit('Maximum walk (metres)', '0')
  edit('Maximum gain (metres)', '12,5')
  edit('Maximum gradient (ratio)', '0.08')
  expect(post).not.toHaveBeenCalled()
  submit()
  await view.findByText('Check the approach.')
  view.getByText(/manoeuvre times are estimates/i)
  view.getByText(/1 min 30 s/)
  const body = String(post.mock.calls[0]?.[0].body)
  expect(body).toContain('"additional_time_seconds":90.00000000000000006')
  expect(JSON.parse(body)).toEqual({
    origin: { latitude: -1.25, longitude: 0 }, destination: { latitude: 3, longitude: -4 },
    additional_time_seconds: 90, max_walk_metres: 0, max_gain_metres: 12.5, max_gradient: 0.08,
    attribute_order: [9, 23, 22, 14, 3, 6, 16, 21, 15, 13, 8],
  })
  edit('Rank for Holy', '2')
  expect(view.queryByText('Check the approach.')).toBeNull()
  expect(view.queryByText(/manoeuvre times are estimates/i)).toBeNull()
})

test('compares live routes in service order and keeps the sample selection independent', async () => {
  const { view, rank, submit } = await setup(async () => Response.json({
    routes: [
      [],
      [{ zone: 1, additionalZones: [2, 3], notices: ['Shared approach.'] }, { zone: 3, notices: [] }],
      report.routes[0],
    ],
    routeInfo: [
      { stretch: false, zoneDataStale: false, additionalTimeSeconds: '0' },
      { stretch: true, zoneDataStale: true, gain: [1, 2, 3], additionalTimeSeconds: '105' },
      report.routeInfo[0],
    ],
    candidateLimitNotice: '',
  }), true)
  rank()
  submit()
  await view.findByText('No stops to review.')
  const choices = within(view.getByRole('group', { name: 'Choose a route' }))
  const empty = choices.getByRole('radio', { name: /Route 1 No stops Within limit .*journey: 0 s/, checked: true })
  const stretch = choices.getByRole('radio', { name: /Route 2 3 zones Stretch route .*journey: 1 min 45 s/ })
  const fitting = choices.getByRole('radio', { name: /Route 3 1 zone Within limit .*journey: 1 min 30 s/ })
  expect(choices.getAllByRole('radio')).toEqual([empty, stretch, fitting])

  const sample = within(screen.getByRole('region', { name: 'Sample journey' }))
  fireEvent.change(sample.getByLabelText('Extra time in minutes'), { target: { value: '1.5' } })
  fireEvent.click(sample.getByRole('button', { name: 'Compare routes' }))
  const sampleChoice = await sample.findByRole('radio', { name: /Route 1/, checked: true })
  expect(sampleChoice.getAttribute('name')).not.toBe(empty.getAttribute('name'))

  fireEvent.click(stretch)
  view.getByText('Shared approach.')
  view.getByText(/Stretch route exceeds/)
  view.getByText(/Zone data is stale/)
  view.getByText('The extra time adds zones 1, 2, and 3.')
  fireEvent.click(view.getByRole('button', { name: 'Next stop' }))
  view.getByText('Stop 2 of 2')
  fireEvent.click(fitting)
  view.getByText('Stop 1 of 1')
  view.getByText('Check the approach.')
  expect(view.queryByText(/Stretch route exceeds|Zone data is stale|The extra time adds/)).toBeNull()
  sample.getByRole('radio', { name: /Route 1/, checked: true })
})

test('rejects invalid numbers and hides error bodies, malformed reports and network details', async () => {
  const { post, view, edit, rank, submit } = await setup(vi.fn()
    .mockResolvedValueOnce(new Response('private details', { status: 503 }))
    .mockResolvedValueOnce(Response.json({ routes: [], candidateLimitNotice: 'private details' }))
    .mockRejectedValueOnce(new Error('private details')))
  rank()
  for (const [label, invalid, valid] of [
    ['Origin latitude', '-91', '-90'], ['Destination longitude', '181', '180'],
    ['Maximum walk (metres)', '0x10', ''], ['Maximum gradient (ratio)', '-1', ''],
    ['Extra time in minutes', '0', '2'],
  ] as const) {
    edit(label, invalid)
    submit()
    await view.findByRole('alert')
    edit(label, valid)
    expect(view.queryByRole('alert')).toBeNull()
  }
  expect(post).not.toHaveBeenCalled()
  for (const message of [/unavailable/i, /invalid report/i, /reach/i]) {
    submit()
    expect((await view.findByRole('alert')).textContent).toMatch(message)
    expect(view.queryByText(/private details/)).toBeNull()
  }
})

test('edits abort a pending request and late reports cannot replace a retry', async () => {
  let finish!: (response: Response) => void
  const late = new Promise<Response>(resolve => { finish = resolve })
  const { post, view, edit, rank, submit } = await setup(vi.fn().mockReturnValueOnce(late)
    .mockResolvedValueOnce(Response.json({ routes: [], routeInfo: [], candidateLimitNotice: '' })))
  rank()
  submit()
  edit('Origin longitude', '2')
  expect(post.mock.calls[0]?.[0].signal?.aborted).toBe(true)
  expect(post.mock.calls[0]?.[0].body).not.toMatch(/max_/)
  submit()
  await view.findByText('No routes were offered.')
  await act(async () => { finish(Response.json(report)) })
  expect(view.queryByText('Check the approach.')).toBeNull()
  view.getByText('No routes were offered.')
})
