import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import type { Journey, Mark } from './journey'
import JourneyReview from './JourneyReview'
import RouteMap from './RouteMap'

vi.mock('./RouteMap', { spy: true })

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const a = { latitude: 57, longitude: 11 }
const b = { latitude: 57, longitude: 12 }
const c = { latitude: 57, longitude: 13 }
const way: Mark = { kind: 'way', osm_type: 'way', osm_id: '9007199254740992', from: 0, to: 1 }
const gate: Mark = { kind: 'barrier', osm_type: 'node', osm_id: '7', from: 1, to: 1, at: b }

function route(first: Mark[], second: Mark[] = []): Journey {
  return {
    locations: [a, b, c],
    legs: [
      { shape: [a, b], warned: !!first.length, marked: first },
      { shape: [b, c], warned: !!second.length, marked: second },
    ],
    zone_data_stale: false,
  }
}

const warning = 'This route includes private property. Please reconsider this route.'
const confirm = 'I confirm taking this route across private property'
const back = 'Back to review'
const accept = 'Use this route'
const button = (name: string) => screen.getByRole('button', { name })
const click = (name: string) => fireEvent.click(button(name))

test('focuses the driving review and lets the driver edit during confirmation without accepting', () => {
  const edit = vi.fn()
  render(<JourneyReview journey={route([way])} onEdit={edit} />)
  expect(document.activeElement).toBe(screen.getByRole('heading', { name: 'Driving route without recommended stops' }))
  expect(screen.getByText('Confirming this driving route cannot approve a withheld stop report.')).toBeTruthy()
  click(accept)
  click('Back to edit')
  expect(edit).toHaveBeenCalledTimes(1)
  expect(screen.queryByText('Route confirmed')).toBeNull()
})

test('shows the checked alternative and warning before a separate, reversible decision for all legs', () => {
  const journey = route([way], [way])
  render(<JourneyReview journey={journey} />)
  const map = screen.getByLabelText('Leg 1')
  expect(vi.mocked(RouteMap).mock.lastCall?.[0].journey).toBe(journey)
  const alert = screen.getByRole('alert')
  expect(alert.textContent).toBe(warning)
  expect(alert.compareDocumentPosition(button(accept)) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(screen.queryByText(confirm)).toBeNull()
  click(accept)
  expect(screen.queryByText('Route confirmed')).toBeNull()
  expect(document.activeElement).toBe(button(back))
  expect(screen.getByLabelText('Leg 1')).toBe(map)
  expect(screen.getByRole('alert')).toBe(alert)
  click(back)
  expect(document.activeElement).toBe(button(accept))
  expect(screen.queryByText(confirm)).toBeNull()
  click(accept)
  click(confirm)
  expect(screen.getByText('Route confirmed')).toBeTruthy()
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  expect(screen.queryByRole('button', { name: accept })).toBeNull()
  expect(screen.getByRole('alert')).toBe(alert)
})

test('ordinary routes show the map without a private warning or confirmation prompt', () => {
  render(<JourneyReview journey={route([])} />)
  expect(screen.getByLabelText('Leg 1')).toBeTruthy()
  expect(screen.queryByRole('alert')).toBeNull()
  expect(screen.queryByRole('button', { name: confirm })).toBeNull()
  expect(screen.queryByRole('button', { name: accept })).toBeNull()
})

test('removing crossings alone keeps confirmation, adding a stretch or warned leg asks again', () => {
  const { rerender } = render(<JourneyReview journey={route([way, gate], [way])} />)
  click(accept)
  click(confirm)
  for (const journey of [route([gate, way], [way]), route([way], [way]), route([way])]) {
    rerender(<JourneyReview journey={journey} />)
    expect(screen.getByText('Route confirmed')).toBeTruthy()
  }
  for (const journey of [route([way, gate]), route([way, gate], [way])]) {
    rerender(<JourneyReview journey={journey} />)
    expect(vi.mocked(RouteMap).mock.lastCall?.[0].journey).toBe(journey)
    expect(screen.queryByText('Route confirmed')).toBeNull()
    expect(screen.queryByText(confirm)).toBeNull()
    click(accept)
    click(confirm)
  }
})

test('a different checked route resets both the open prompt and any previous confirmation', () => {
  const { rerender } = render(<JourneyReview journey={route([way])} />)
  click(accept)
  rerender(<JourneyReview journey={route([{ ...way, osm_id: '9007199254740993' }])} />)
  expect(screen.queryByText(confirm)).toBeNull()
  click(accept)
  click(confirm)
  const changed = route([{ ...way, osm_id: '9007199254740993' }])
  changed.legs[1]!.shape = [b, a, c]
  rerender(<JourneyReview journey={changed} />)
  expect(screen.queryByText('Route confirmed')).toBeNull()
  click(accept)
  click(confirm)
  rerender(<JourneyReview journey={{ ...changed, locations: [a, a, c] }} />)
  expect(button(accept)).toBeTruthy()
  rerender(<JourneyReview journey={route([])} />)
  expect(screen.queryByRole('alert')).toBeNull()
  rerender(<JourneyReview journey={route([way])} />)
  expect(button(accept)).toBeTruthy()
})

test('review actions stay local even inside a submission form', () => {
  const submit = vi.fn()
  const send = vi.fn()
  vi.stubGlobal('fetch', send)
  const save = vi.spyOn(Storage.prototype, 'setItem')
  render(<form onSubmit={submit}><JourneyReview journey={route([way])} /></form>)
  click(accept)
  click(back)
  click(accept)
  click(confirm)
  expect(submit).not.toHaveBeenCalled()
  expect(send).not.toHaveBeenCalled()
  expect(save).not.toHaveBeenCalled()
})

test('presents the private key, entry stretch and in-transit gate before asking, and rechecks a moved gate', () => {
  function alternative(at: number) {
    const shape = [a, { ...a, longitude: 11.25 }, { ...a, longitude: 11.75 }, b]
    const journey = route([way, { ...gate, at: shape[at], from: at, to: at }])
    journey.legs[0]!.shape = shape
    return journey
  }
  const { rerender } = render(<JourneyReview journey={alternative(1)} />)
  expect(screen.getByText('Private property')).toBeTruthy()
  expect(screen.getByLabelText('Private stretch 1')).toBeTruthy()
  const before = screen.getByLabelText('Private gate 2').getAttribute('transform')
  expect(screen.getByRole('alert').textContent).toBe(warning)
  expect(screen.queryByText(confirm)).toBeNull()
  click(accept)
  click(confirm)
  rerender(<JourneyReview journey={alternative(2)} />)
  expect(screen.getByLabelText('Private gate 2').getAttribute('transform')).not.toBe(before)
  expect(screen.queryByText('Route confirmed')).toBeNull()
  expect(button(accept)).toBeTruthy()
})
