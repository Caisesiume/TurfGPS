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
