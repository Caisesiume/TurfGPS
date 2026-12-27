import { cleanup, fireEvent, isInaccessible, render, screen, act } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import SampleJourney from './SampleJourney'
import { apiBaseUrl } from './api'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const offers = {
  routes: [[], [{ zone: 1, additionalZones: [2, 3], notices: ['Check the approach.'] }]],
  routeInfo: [{ stretch: false, zoneDataStale: false }, { stretch: true, gain: [1, 2, 3], zoneDataStale: true }],
  candidateLimitNotice: 'Candidate search limited.',
}
function answer(data: unknown) {
  return Response.json(data)
}
function setup(reply: () => Promise<Response>) {
  const request = vi.fn(async (url: string, init?: RequestInit) =>
    init?.method === 'POST' && url === `${apiBaseUrl}/recommendations` ? reply() : new Response('ok'))
  vi.stubGlobal('fetch', request)
  render(<SampleJourney />)
  const field = screen.getByLabelText('Extra time in minutes')
  const change = (value: string) => fireEvent.change(field, { target: { value } })
  const submit = () => fireEvent.click(screen.getByRole('button', { name: 'Compare routes' }))
  return { request, field, change, submit }
}

test('sends an exact user budget and renders a shared stretch with disclosures', async () => {
  const { field, request, change, submit } = setup(async () => answer(offers))
  expect((field as HTMLInputElement).value).toBe('')
  change('9.000000000000000001')
  submit()
  await screen.findByText('Candidate search limited.')
  const init = request.mock.calls.at(-1)?.[1]
  expect(init?.body).toContain('"additional_time_seconds":540.00000000000000006')
  expect(init?.credentials).toBe('omit')
  screen.getByText('No stops to review.')
  fireEvent.click(screen.getByRole('radio', { name: /Route 2.*Stretch route/ }))
  screen.getByText('The extra time adds zones 1, 2, and 3.')
  screen.getByText('Zones 1, 2, 3')
  screen.getByText('Check the approach.')
  screen.getByText(/Zone data is stale/)
  change('3')
  expect(screen.queryByText('Zones 1, 2, 3')).toBeNull()
})

test('keeps walking disclosures with the selected route and visit when zones repeat', async () => {
  const approach = 'The final approach is unmapped, so the estimate is uncertain.'
  const profile = 'The elevation profile is incomplete, so the estimate is uncertain.'
  const { change, submit } = setup(async () => answer({
    routes: [
      [{ zone: 7, notices: [approach, profile] }, { zone: 8, notices: [] }],
      [{ zone: 7, additionalZones: [9], notices: [profile] }, { zone: 8, notices: [approach] }],
    ],
    routeInfo: [{ stretch: false, zoneDataStale: false }, { stretch: true, gain: [9], zoneDataStale: true }],
    candidateLimitNotice: '',
  }))
  change('9')
  submit()
  await screen.findByRole('heading', { name: 'Zone 7' })
  screen.getByText(approach)
  screen.getByText(profile)
  fireEvent.click(screen.getByRole('button', { name: 'Next stop' }))
  screen.getByText('Zone 8')
  expect(screen.queryByText(approach)).toBeNull()
  expect(screen.queryByText(profile)).toBeNull()

  fireEvent.click(screen.getByRole('radio', { name: /Route 2.*Stretch route/ }))
  screen.getByText('Zones 7, 9')
  screen.getByText('The extra time adds zone 9.')
  screen.getByText(/Zone data is stale/)
  screen.getByText(profile)
  expect(screen.queryByText(approach)).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Next stop' }))
  screen.getByText('Zone 8')
  screen.getByText(approach)
  expect(screen.queryByText(profile)).toBeNull()

  fireEvent.click(screen.getByRole('radio', { name: /Route 1.*Within limit/ }))
  screen.getByText('Zone 7')
  screen.getByText(approach)
  screen.getByText(profile)
  expect(screen.queryByText(/Zone data is stale/)).toBeNull()
  expect(screen.queryByText(/The extra time/)).toBeNull()

  fireEvent.click(screen.getByRole('radio', { name: /Route 2.*Stretch route/ }))
  screen.getByText('Zones 7, 9')
  screen.getByText(profile)
  expect(screen.queryByText(approach)).toBeNull()
})

test('ignores a late response and allows a retry', async () => {
  let finish!: (response: Response) => void
  const late = new Promise<Response>(resolve => { finish = resolve })
  const { request, change, submit } = setup(vi.fn().mockReturnValueOnce(late).mockResolvedValueOnce(answer({ routes: [], routeInfo: [], candidateLimitNotice: '' })))
  change('3')
  submit()
  const pending = request.mock.calls.at(-1)?.[1]?.signal
  change('2')
  expect(pending?.aborted).toBe(true)
  submit()
  await screen.findByText('No routes were offered.')
  await act(async () => { finish(answer(offers)) })
  expect(screen.queryByText('Candidate search limited.')).toBeNull()
})

test('rejects invalid budgets before the request and ignores incomplete service reports', async () => {
  const { request, change, submit } = setup(async () => answer({ routes: [], candidateLimitNotice: '' }))
  for (const invalid of ['0', '-1', '1e4', '1.2.3']) {
    change(invalid)
    submit()
    await screen.findByText('Enter a positive number of minutes.')
  }
  expect(request).not.toHaveBeenCalled()
  change('0,1')
  submit()
  await screen.findByText('The service returned an invalid report.')
  expect(request.mock.calls.at(-1)?.[1]?.body).toContain('"additional_time_seconds":6}')
})

const refusal = 'This route includes private property. Please reconsider this route.'
const noStops = 'No stops can be shown.'

test('a 422 replaces stops with a private property alert until an edit or successful retry', async () => {
  const confirm = vi.fn()
  vi.stubGlobal('confirm', confirm)
  const { change, submit } = setup(vi.fn()
    .mockResolvedValueOnce(Response.json(offers))
    .mockResolvedValueOnce(new Response('provider details', { status: 422 }))
    .mockResolvedValueOnce(new Response(null, { status: 422 }))
    .mockResolvedValueOnce(Response.json(offers)))
  change('9')
  submit()
  fireEvent.click(await screen.findByRole('radio', { name: /Route 2/ }))
  screen.getByText('Zones 1, 2, 3')

  submit()
  const alert = await screen.findByRole('alert')
  expect(alert.textContent).toContain(refusal)
  expect(alert.textContent).toContain(noStops)
  expect(isInaccessible(screen.getByText(refusal, { exact: false }))).toBe(false)
  expect(screen.queryByText(/provider details/)).toBeNull()
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(screen.queryByRole('alertdialog')).toBeNull()
  expect(screen.queryByText('Zones 1, 2, 3')).toBeNull()
  expect(screen.queryByText('Check the approach.')).toBeNull()
  expect(screen.queryByRole('group', { name: 'Choose a route' })).toBeNull()
  expect(screen.queryByRole('button', { name: /confirm|proceed|continue/i })).toBeNull()
  expect(confirm).not.toHaveBeenCalled()

  change('3')
  expect(screen.queryByRole('alert')).toBeNull()
  submit()
  const retryAlert = await screen.findByRole('alert')
  expect(retryAlert.textContent).toContain(refusal)
  expect(retryAlert.textContent).toContain(noStops)
  submit()
  await screen.findByText('Candidate search limited.')
  expect(screen.queryByRole('alert')).toBeNull()
})

test.each([
  [503, 'unavailable'],
  [504, 'timed out'],
  [200, 'invalid report'],
] as const)('handles %i without exposing provider details', async (status, message) => {
  const { change, submit } = setup(async () => new Response('secret details', { status }))
  change('9')
  submit()
  const error = await screen.findByRole('alert')
  expect(error.textContent).toContain(message)
  expect(error.textContent).not.toContain(refusal)
  expect(error.textContent).not.toContain(noStops)
  expect(error.textContent).not.toContain('secret details')
})

test('opts into a complete order, replaces it and returns to the original sample', async () => {
  const { request, change, submit } = setup(async () => answer(offers))
  change('3')
  async function compare() {
    submit()
    await screen.findByText('Candidate search limited.')
    return JSON.parse(String(request.mock.calls.at(-1)?.[1]?.body))
  }
  const sample = await compare()
  expect(sample).not.toHaveProperty('attribute_order')
  const toggle = screen.getByRole('checkbox', { name: 'Use my attribute order' })
  fireEvent.click(toggle)
  expect(screen.queryByText('Candidate search limited.')).toBeNull()
  expect(screen.getAllByRole('combobox')).toHaveLength(11)
  const initial = [23, 22, 14, 3, 6, 16, 21, 15, 13, 8, 9]
  expect(await compare()).toEqual({ ...sample, attribute_order: initial })
  fireEvent.change(screen.getByRole('combobox', { name: 'Rank for Holy' }), { target: { value: '1' } })
  expect(screen.queryByText('Candidate search limited.')).toBeNull()
  expect(await compare()).toEqual({ ...sample, attribute_order: [9, ...initial.slice(0, -1)] })
  fireEvent.click(toggle)
  expect(await compare()).toEqual(sample)
  fireEvent.click(toggle)
  expect(await compare()).toEqual({ ...sample, attribute_order: initial })
})

test('dragging a preference aborts an outstanding comparison and ignores a late report', async () => {
  let finish!: (response: Response) => void
  const late = new Promise<Response>(resolve => { finish = resolve })
  const { request, change, submit } = setup(vi.fn().mockReturnValueOnce(late).mockResolvedValueOnce(answer(offers)))
  change('4')
  fireEvent.click(screen.getByRole('checkbox', { name: 'Use my attribute order' }))
  submit()
  const pending = request.mock.calls[0]?.[1]?.signal
  fireEvent.dragStart(screen.getByText('Summit'))
  fireEvent.drop(screen.getByText('National Park'))
  expect(pending?.aborted).toBe(true)
  await act(async () => { finish(answer(offers)) })
  expect(screen.queryByText('Candidate search limited.')).toBeNull()
  submit()
  await screen.findByText('Candidate search limited.')
  expect(JSON.parse(String(request.mock.calls[1]?.[1]?.body)).attribute_order.slice(0, 3)).toEqual([22, 23, 14])
})
