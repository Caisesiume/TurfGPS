import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { apiBaseUrl } from './api'
import LiveJourney from './LiveJourney'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const origin = { latitude: 59.5, longitude: 18 }
const destination = { latitude: 60, longitude: 19 }
const review = 'Review driving route'
const title = 'Driving route without recommended stops'

function journey(...via: typeof origin[]) {
  const locations = [origin, ...via, destination]
  return Response.json({
    locations, zone_data_stale: false,
    legs: locations.slice(1).map((end, i) => ({ shape: [locations[i], end], warned: false })),
  })
}

function edit(name: string, value: string) {
  fireEvent.change(screen.getByLabelText(name), { target: { value } })
}

function click(name: string) {
  fireEvent.click(screen.getByRole('button', { name }))
}

function setup() {
  const post = vi.fn<typeof fetch>()
  vi.stubGlobal('fetch', post)
  render(<LiveJourney />)
  edit('Origin latitude', '59,5')
  edit('Origin longitude', '18')
  edit('Destination latitude', '60')
  edit('Destination longitude', '19')
  edit('Extra time in minutes', '2,5')
  return post
}

test('reviews ordered locations with exact extra time and no ranks', async () => {
  const post = setup()
  edit('Extra time in minutes', '1,500000000000000001')
  const via = [{ latitude: 59.8, longitude: 18 }, { latitude: 59.6, longitude: 18 }]
  post.mockResolvedValueOnce(journey(...via))
  for (const i of [1, 2]) {
    click('Add intermediate destination')
    edit(`Intermediate ${i} latitude`, i === 1 ? '59.6' : '59.8')
    edit(`Intermediate ${i} longitude`, '18')
  }
  click('Move intermediate 2 up')
  edit('Maximum walk (metres)', 'invalid')
  expect(post).not.toHaveBeenCalled()
  click(review)
  await screen.findByRole('heading', { name: title })
  expect(post).toHaveBeenCalledTimes(1)
  expect(post).toHaveBeenCalledWith(`${apiBaseUrl}/journeys`, expect.objectContaining({ method: 'POST' }))
  const body = String(post.mock.calls[0]?.[1]?.body)
  expect(body).toContain('"additional_time_seconds":90.00000000000000006')
  expect(JSON.parse(body)).toEqual({ origin, intermediates: via, destination, additional_time_seconds: 90 })
  click('Remove intermediate 1')
  expect(screen.queryByText(title)).toBeNull()
  edit('Intermediate 1 longitude', '181')
  click(review)
  expect(screen.getByRole('alert').textContent).toMatch(/decimal degrees/)
  expect(post).toHaveBeenCalledTimes(1)
})

test('drops late reviews after edits and history restoration, and clears results on refusal and retry', async () => {
  const post = setup()
  for (const change of [
    () => edit('Extra time in minutes', '5'),
    () => fireEvent(window, new PageTransitionEvent('pageshow', { persisted: true })),
  ]) {
    let finish!: () => void
    post.mockReturnValueOnce(new Promise<Response>(resolve => { finish = () => resolve(journey()) }))
    click(review)
    change()
    expect(post.mock.lastCall?.[1]?.signal?.aborted).toBe(true)
    await act(async () => { finish() })
    expect(screen.queryByText(title)).toBeNull()
  }
  edit('Extra time in minutes', '2')
  post.mockResolvedValueOnce(journey())
    .mockResolvedValueOnce(new Response('provider details', { status: 502 }))
    .mockResolvedValueOnce(journey())
  click(review)
  await screen.findByText(title)
  click(review)
  expect(screen.queryByText(title)).toBeNull()
  expect((await screen.findByRole('alert')).textContent).toMatch(/driving route/i)
  expect(screen.queryByText(/provider details/)).toBeNull()
  click(review)
  await screen.findByText(title)
  expect(screen.queryByRole('alert')).toBeNull()
  fireEvent(window, new PageTransitionEvent('pageshow', { persisted: true }))
  expect(screen.queryByText(title)).toBeNull()
})

test('planning replaces a driving review and a withheld report never requests a substitute', async () => {
  const post = setup()
  edit('Extra time in minutes', '5')
  fireEvent.click(screen.getByLabelText('Use my attribute order'))
  post.mockResolvedValueOnce(journey()).mockResolvedValueOnce(new Response(null, { status: 422 }))
  click(review)
  await screen.findByText(title)
  click('Plan journey')
  await screen.findByText('No stops can be shown.')
  expect(screen.queryByText(title)).toBeNull()
  expect(post.mock.calls.map(([url]) => url)).toEqual([`${apiBaseUrl}/journeys`, `${apiBaseUrl}/recommendations`])
})

test('switching actions cancels stale responses and a retry starts a fresh warning review', async () => {
  const post = setup()
  edit('Extra time in minutes', '5')
  fireEvent.click(screen.getByLabelText('Use my attribute order'))
  const shape = [origin, destination]
  const warned = () => Response.json({
    locations: shape, zone_data_stale: false,
    legs: [{ shape, warned: true, marked: [{ kind: 'way', osm_type: 'w', osm_id: 7, from: 0, to: 1 }] }],
  })
  let finish!: () => void
  post.mockReturnValueOnce(new Promise<Response>(resolve => {
    finish = () => resolve(new Response(null, { status: 422 }))
  })).mockResolvedValueOnce(warned()).mockResolvedValueOnce(warned())
  click('Plan journey')
  click(review)
  expect(post.mock.calls[0]?.[1]?.signal?.aborted).toBe(true)
  await screen.findByText('Use this route')
  await act(async () => { finish() })
  expect(screen.queryByText('No stops can be shown.')).toBeNull()
  click('Use this route')
  click('I confirm taking this route across private property')
  screen.getByText('Route confirmed')
  click(review)
  await screen.findByText('Use this route')
  expect(screen.queryByText('Route confirmed')).toBeNull()
  edit('Origin longitude', '17')
  expect(screen.queryByText('Use this route')).toBeNull()
})

test('requires positive minutes before requesting a driving route', () => {
  const post = setup()
  const minutes = screen.getByLabelText('Extra time in minutes')
  const settings = screen.getByRole('heading', { name: 'Stop recommendations' })
  expect(minutes.compareDocumentPosition(settings) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  for (const invalid of ['', '0', '-1', '1e2']) {
    edit('Extra time in minutes', invalid)
    click(review)
    expect(screen.getByRole('alert').textContent).toMatch(/positive number of minutes/i)
    expect(post).not.toHaveBeenCalled()
  }
})

test('moves keyboard focus and scrolls to the driving result', async () => {
  const post = setup()
  post.mockResolvedValueOnce(journey())
  const scroll = vi.fn()
  const original = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'scrollIntoView')
  Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', { configurable: true, value: scroll })
  try {
    screen.getByLabelText('Extra time in minutes').focus()
    click(review)
    const result = await screen.findByRole('heading', { name: title })
    expect(document.activeElement).toBe(result)
    expect(scroll.mock.contexts).toContain(result)
  } finally {
    if (original) Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', original)
    else Reflect.deleteProperty(HTMLElement.prototype, 'scrollIntoView')
  }
})

test('Enter in shared fields cannot select an action, even with ranks set', async () => {
  const post = setup()
  post.mockResolvedValueOnce(journey())
  for (const label of ['Origin latitude', 'Destination longitude', 'Extra time in minutes']) {
    const input = screen.getByLabelText<HTMLInputElement>(label)
    input.focus()
    // jsdom does not activate the default submit button on Enter.
    if (fireEvent.keyDown(input, { key: 'Enter' })) {
      const form = input.form!
      const submit = Array.from(form.elements).find(el => el instanceof HTMLButtonElement && el.type === 'submit')
      if (submit) fireEvent.click(submit)
      else fireEvent.submit(form)
    }
    expect(screen.queryByRole('alert')).toBeNull()
    expect(post).not.toHaveBeenCalled()
    if (label === 'Origin latitude') fireEvent.click(screen.getByLabelText('Use my attribute order'))
  }
  click(review)
  await screen.findByText(title)
  expect(post).toHaveBeenCalledTimes(1)
  expect(post.mock.calls[0]?.[0]).toBe(`${apiBaseUrl}/journeys`)
  expect(JSON.parse(String(post.mock.calls[0]?.[1]?.body))).toEqual({ origin, destination, additional_time_seconds: 150 })
})
