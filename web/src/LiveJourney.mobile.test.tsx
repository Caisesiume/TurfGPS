import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import LiveJourney from './LiveJourney'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

test('keeps the ranking choice and planning action outside the collapsible settings', () => {
  render(<LiveJourney />)
  const choice = screen.getByRole('checkbox', { name: 'Use my attribute order', description: /zone types/ })
  expect(choice.getAttribute('aria-required')).toBe('true')
  const plan = screen.getByRole('button', { name: 'Plan journey' })
  const drive = screen.getByRole('button', { name: 'Review driving route' })
  expect(choice.closest('details')).toBeNull()
  expect(plan.closest('details')).toBeNull()
  expect(plan.compareDocumentPosition(drive) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(screen.getByLabelText('Maximum walk (metres)').closest('details')?.open).toBe(false)
  fireEvent.click(choice)
  const rank = screen.getByLabelText<HTMLSelectElement>('Rank for Holy')
  const panel = rank.closest('details')!
  expect(panel.open).toBe(true)
  fireEvent.change(rank, { target: { value: '1' } })
  fireEvent.click(panel.querySelector('summary')!)
  expect(panel.open).toBe(false)
  expect(rank.value).toBe('1')
  expect(screen.getByRole('button', { name: 'Plan journey' })).toBe(plan)
})

const origin = { latitude: 57, longitude: 11 }
const destination = { latitude: 58, longitude: 12 }
const legs = [{ shape: [origin, destination], warned: false }]

function enterTrip() {
  render(<LiveJourney />)
  for (const [label, value] of [
    ['Origin latitude', '57'], ['Origin longitude', '11'],
    ['Destination latitude', '58'], ['Destination longitude', '12'],
    ['Extra time in minutes', '3,5'],
  ] as const) {
    fireEvent.change(screen.getByLabelText(label), { target: { value } })
  }
  return screen.getByLabelText<HTMLInputElement>('Extra time in minutes')
}

test('editing closes the driving review and restores the trigger without resetting trip inputs', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => Response.json({
    locations: [origin, destination], legs, zone_data_stale: false,
  })))
  const time = enterTrip()
  const drive = screen.getByRole('button', { name: 'Review driving route' })
  fireEvent.click(drive)
  const back = await screen.findByRole('button', { name: 'Back to edit' })
  expect(time.form?.hasAttribute('inert')).toBe(true)
  fireEvent.click(back)
  expect(back.isConnected).toBe(false)
  expect(time.form?.hasAttribute('inert')).toBe(false)
  expect(document.activeElement).toBe(drive)
  expect(screen.getByLabelText('Extra time in minutes')).toBe(time)
  expect(time.value).toBe('3,5')
})

test('opens a mapped report once and restores the same ranked trip on edit', async () => {
  const name = 'LongUnbrokenHillName'.repeat(3)
  const map = {
    legs: [{ shape: [origin, destination] }],
    zones: [{ id: 7, name, ...origin, stop: origin, facts: { takeoverPoints: 180, pointsPerHour: 5 } }],
  }
  vi.stubGlobal('fetch', vi.fn(async () => Response.json({
    routes: [[{ zone: 7, notices: [] }]],
    routeInfo: [{ stretch: false, zoneDataStale: false, map }],
    candidateLimitNotice: '',
  })))
  const time = enterTrip()
  fireEvent.click(screen.getByLabelText('Use my attribute order'))
  const rank = screen.getByLabelText<HTMLSelectElement>('Rank for Holy')
  fireEvent.change(rank, { target: { value: '1' } })
  const plan = screen.getByRole('button', { name: 'Plan journey' })
  fireEvent.click(plan)
  const edit = await screen.findByRole('button', { name: 'Back to edit' })
  expect(time.form?.hasAttribute('inert')).toBe(true)
  expect(screen.getByRole('region', { name: 'Route with zones' }).contains(edit)).toBe(true)
  fireEvent.click(screen.getByRole('button', { name: 'Review zones' }))
  expect(document.activeElement).toBe(screen.getByRole('heading', { name }))
  expect(screen.getByText('180 pts · 5 pts/h')).toBeTruthy()
  expect(screen.getByRole('group', { name: 'Map key' })).toBeTruthy()
  expect(screen.getByRole('img', { name: /Driving route/ })).toBeTruthy()
  fireEvent.click(edit)
  expect(edit.isConnected).toBe(false)
  expect(document.activeElement).toBe(plan)
  expect(screen.getByLabelText('Rank for Holy')).toBe(rank)
  expect(rank.value).toBe('1')
})

function paste(label: string, text: string) {
  return fireEvent.paste(screen.getByLabelText(label), { clipboardData: { getData: () => text } })
}

test('pasting Maps coordinates into either field fills only that row, including a waypoint', () => {
  const time = enterTrip()
  fireEvent.click(screen.getByRole('button', { name: 'Add intermediate destination' }))
  expect(paste('Origin latitude', '  -33.865, 151.2090  ')).toBe(false)
  expect(paste('Intermediate 1 longitude', '59.30,18.05')).toBe(false)
  expect(paste('Destination longitude', '90, -180')).toBe(false)
  expect(Object.fromEntries(new FormData(time.form!))).toMatchObject({
    originLatitude: '-33.865', originLongitude: '151.2090',
    via0Latitude: '59.30', via0Longitude: '18.05',
    destinationLatitude: '90', destinationLongitude: '-180',
  })
})

test('only splits complete, in-range pairs and leaves single decimal pastes to the browser', () => {
  const time = enterTrip()
  for (const text of ['91, 15', '45, -180.01', '1e1, 20', '1, 2, 3', '45, ', '45, 10°', 'x45, 10']) {
    paste('Origin longitude', text)
    expect(Object.fromEntries(new FormData(time.form!))).toMatchObject({ originLatitude: '57', originLongitude: '11' })
  }
  expect(paste('Origin latitude', '59,25')).toBe(true)
  expect(paste('Origin longitude', '18.05')).toBe(true)
})

test('pasting a new pair dismisses the previous driving review', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => Response.json({
    locations: [origin, destination], legs, zone_data_stale: false,
  })))
  const time = enterTrip()
  fireEvent.click(screen.getByRole('button', { name: 'Review driving route' }))
  const back = await screen.findByRole('button', { name: 'Back to edit' })
  paste('Origin longitude', '59.3, 18.1')
  expect(back.isConnected).toBe(false)
  expect(time.form?.hasAttribute('inert')).toBe(false)
})
