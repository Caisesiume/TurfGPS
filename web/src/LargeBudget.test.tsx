import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import LiveJourney from './LiveJourney'
import { apiBaseUrl } from './api'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

// FR-057: match the exact-fit cases in budget_range_test.go.
test.each([
  ['1501.00210000005', '90060.126000003'],
  ['10507.01470000035', '630420.882000021'],
])('submits %s extra minutes as exact seconds', async (minutes, seconds) => {
  const post = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(async () =>
    Response.json({ routes: [], routeInfo: [], candidateLimitNotice: '' }))
  vi.stubGlobal('fetch', post)
  render(<LiveJourney />)
  const edit = (name: string, value: string) => fireEvent.change(screen.getByLabelText(name), { target: { value } })
  edit('Origin latitude', '59')
  edit('Origin longitude', '17.99')
  edit('Destination latitude', '59')
  edit('Destination longitude', '18.01')
  edit('Extra time in minutes', minutes)
  fireEvent.click(screen.getByLabelText('Use my attribute order'))
  fireEvent.click(screen.getByRole('button', { name: 'Plan journey' }))

  await screen.findByText('No routes were offered.')
  expect(post).toHaveBeenCalledExactlyOnceWith(`${apiBaseUrl}/recommendations`, expect.objectContaining({ method: 'POST' }))
  // JSON.parse would round the decimal before comparison.
  expect(String(post.mock.calls[0]?.[1].body).match(/"additional_time_seconds":([^,}]+)/)?.[1]).toBe(seconds)
})
