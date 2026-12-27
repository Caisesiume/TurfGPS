import { act, cleanup, fireEvent, isInaccessible, render, screen, within } from '@testing-library/react'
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

const refusal = 'This route includes private property. Please reconsider this route.'
const noStops = 'No stops can be shown.'

test('a 422 replaces stops with a private property alert until an edit or successful retry', async () => {
  const confirm = vi.fn()
  vi.stubGlobal('confirm', confirm)
  const { view, edit, rank, submit } = await setup(vi.fn()
    .mockResolvedValueOnce(Response.json(report))
    .mockResolvedValueOnce(new Response('provider details', { status: 422 }))
    .mockResolvedValueOnce(new Response(null, { status: 422 }))
    .mockResolvedValueOnce(Response.json(report)))
  rank()
  submit()
  await view.findByText('Zone 7')

  submit()
  const alert = await view.findByRole('alert')
  expect(alert.textContent).toContain(refusal)
  expect(alert.textContent).toContain(noStops)
  expect(isInaccessible(view.getByText(refusal, { exact: false }))).toBe(false)
  expect(view.queryByText(/provider details/)).toBeNull()
  expect(view.queryByRole('dialog')).toBeNull()
  expect(view.queryByRole('alertdialog')).toBeNull()
  expect(view.queryByText('Zone 7')).toBeNull()
  expect(view.queryByText('Check the approach.')).toBeNull()
  expect(view.queryByRole('group', { name: 'Choose a route' })).toBeNull()
  expect(view.queryByRole('button', { name: /confirm|proceed|continue/i })).toBeNull()
  expect(confirm).not.toHaveBeenCalled()

  edit('Origin longitude', '2')
  expect(view.queryByRole('alert')).toBeNull()
  submit()
  const retryAlert = await view.findByRole('alert')
  expect(retryAlert.textContent).toContain(refusal)
  expect(retryAlert.textContent).toContain(noStops)
  submit()
  await view.findByText('Zone 7')
  expect(view.queryByRole('alert')).toBeNull()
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
    const error = await view.findByRole('alert')
    expect(error.textContent).toMatch(message)
    expect(error.textContent).not.toContain(refusal)
    expect(error.textContent).not.toContain(noStops)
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

test('keeps typed coordinates with their row and sends one ordered journey', async () => {
  const { post, view, edit, rank, submit } = await setup(async () => Response.json(report))
  const click = (name: string) => fireEvent.click(view.getByRole('button', { name }))
  rank()
  edit('Maximum walk (metres)', '42')
  for (const i of [1, 2]) {
    click('Add intermediate destination')
    edit(`Intermediate ${i} latitude`, `+${i},50`)
    edit(`Intermediate ${i} longitude`, `-${i}`)
  }
  click('Move intermediate 2 up')
  const first = view.getByLabelText<HTMLInputElement>('Intermediate 1 latitude')
  expect(first.value).toBe('+2,50')
  expect(document.activeElement).toBe(first)
  submit()
  await view.findByText('Check the approach.')
  view.getByText(/1 min 30 s/)
  const body = String(post.mock.calls[0]?.[0].body)
  expect(body).toContain('"additional_time_seconds":90.00000000000000006')
  expect(JSON.parse(body)).toMatchObject({
    intermediates: [{ latitude: 2.5, longitude: -2 }, { latitude: 1.5, longitude: -1 }],
    max_walk_metres: 42, attribute_order: expect.any(Array),
  })
  click('Move intermediate 1 down')
  expect(view.queryByText('Check the approach.')).toBeNull()
  click('Remove intermediate 1')
  expect(view.getByLabelText('Intermediate 1 latitude')).toBe(first)
  click('Remove intermediate 1')
  submit()
  await view.findByText('Check the approach.')
  expect(JSON.parse(String(post.mock.calls[1]?.[0].body))).not.toHaveProperty('intermediates')
})

test('blocks incomplete and invalid intermediates before sending', async () => {
  const { post, view, edit, rank, submit } = await setup(async () => Response.json(report))
  rank()
  fireEvent.click(view.getByRole('button', { name: 'Add intermediate destination' }))
  edit('Intermediate 1 latitude', '90')
  submit()
  expect(view.getByLabelText<HTMLInputElement>('Intermediate 1 longitude').validity.valueMissing).toBe(true)
  for (const longitude of [' ', '180.01', '1e2']) {
    edit('Intermediate 1 longitude', longitude)
    submit()
    expect(view.getByRole('alert').textContent).toMatch(/decimal degrees/)
  }
  expect(post).not.toHaveBeenCalled()
})

test('intermediate edits abort pending plans and ignore late reports', async () => {
  let finish!: () => void
  const { post, view, edit, rank, submit } = await setup(() =>
    new Promise<Response>(resolve => { finish = () => resolve(Response.json(report)) }))
  rank()
  const add = 'Add intermediate destination'
  for (const action of [add, add, 'Move intermediate 1 down', 'edit', 'Remove intermediate 2']) {
    submit()
    if (action === 'edit') edit('Intermediate 1 longitude', '4,5')
    else fireEvent.click(view.getByRole('button', { name: action }))
    expect(post.mock.lastCall?.[0].signal?.aborted).toBe(true)
    await act(async () => { finish() })
    expect(view.queryByText('Check the approach.')).toBeNull()
    if (action === add) {
      const i = post.mock.calls.length
      edit(`Intermediate ${i} latitude`, String(i))
      edit(`Intermediate ${i} longitude`, '0')
    }
  }
})
