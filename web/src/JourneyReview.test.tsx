import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import type { Journey, Mark } from './journey'
import JourneyReview, { RouteConfirmation, type VerifiedVisit } from './JourneyReview'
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

const privateRoad = 'Requires private road'
const visits: VerifiedVisit[] = [
  { visitId: 'first', stop: b, zones: [{ id: 7, name: 'Park' }], privateRoadAssociation: null, notices: ['Check signs'] },
  { visitId: 'return', stop: b, zones: [{ id: 8, name: 'Hill' }, { id: 9, name: 'Lake' }],
    privateRoadAssociation: 'entry', notices: ['Stopping unverified', 'Walk uphill'] },
  { visitId: 'last', stop: c, zones: [{ id: 10, name: 'Pier' }], privateRoadAssociation: 'exit', notices: [] },
]

test('keeps one disclosure beside each affected visit through one route confirmation', () => {
  render(<RouteConfirmation journey={route([way], [way])} verifiedVisits={visits} />)
  function checkVisits() {
    expect(screen.getByRole('alert').textContent).toBe(warning)
    const rows = screen.getAllByRole('listitem')
    expect(rows).toHaveLength(3)
    expect(rows[0]!.textContent).toContain('Park')
    expect(rows[0]!.textContent).toContain('Check signs')
    expect(rows[0]!.textContent).not.toContain(privateRoad)
    const labels = screen.getAllByText(privateRoad)
    expect(labels.map(label => label.previousElementSibling?.textContent)).toEqual(['Hill, Lake', 'Pier'])
    expect(rows[1]!.contains(labels[0]!)).toBe(true)
    expect(rows[1]!.contains(screen.getByText('Stopping unverified'))).toBe(true)
    expect(rows[1]!.contains(screen.getByText('Walk uphill'))).toBe(true)
    expect(rows[2]!.contains(labels[1]!)).toBe(true)
  }
  checkVisits()
  click(accept)
  checkVisits()
  click(confirm)
  checkVisits()
  expect(screen.getByRole('status').textContent).toBe('Route confirmed')
  expect(screen.queryByRole('button')).toBeNull()
})

test('rechecks the prompt and consent on visit replacement, reassociation, reorder, undo or rerouting', () => {
  const view = (ordered: VerifiedVisit[], journey = route([way])) =>
    <RouteConfirmation journey={journey} verifiedVisits={ordered} />
  const { rerender } = render(view(visits))
  const first = visits[0]!
  const second = visits[1]!
  click(accept)
  rerender(view([{ ...first, privateRoadAssociation: 'entry' }, { ...second, privateRoadAssociation: null }, visits[2]!]))
  expect(screen.queryByText(confirm)).toBeNull()
  expect(screen.getAllByText(privateRoad)[0]!.previousElementSibling?.textContent).toBe('Park')
  const changed = route([way])
  changed.legs[1]!.shape = [b, a, c]
  for (const next of [
    view(visits),
    view([{ ...first, visitId: 'replacement' }, second, visits[2]!]),
    view(visits),
    view([first, { ...second, privateRoadAssociation: 'other' }, visits[2]!]),
    view(visits),
    view([second, first, visits[2]!]),
    view([second, first, visits[2]!], changed),
  ]) {
    click(accept)
    click(confirm)
    expect(screen.getByText('Route confirmed')).toBeTruthy()
    rerender(next)
    expect(screen.queryByText('Route confirmed')).toBeNull()
    expect(button(accept)).toBeTruthy()
  }
})

test('keeps long stops keyboard-scrollable separately from the caution and actions', () => {
  const long = Array.from({ length: 30 }, (_, i) => ({
    ...visits[1]!, visitId: String(i), notices: ['LongLabel'.repeat(30)],
  }))
  render(<RouteConfirmation journey={route([way])} verifiedVisits={long} />)
  const list = screen.getByRole('region', { name: 'Stops and route details' })
  expect(list.tabIndex).toBe(0)
  list.focus()
  expect(document.activeElement).toBe(list)
  expect(list.classList.contains('overflow-y-auto')).toBe(true)
  expect(list.classList.contains('wrap-anywhere')).toBe(true)
  expect(list.contains(screen.getByRole('list', { name: 'Route stops' }))).toBe(true)
  expect(list.contains(screen.getByRole('alert'))).toBe(false)
  expect(list.contains(button(accept))).toBe(false)
  click(accept)
  expect(list.contains(button(back))).toBe(false)
  expect(list.contains(button(confirm))).toBe(false)
  expect(document.activeElement).toBe(button(back))
})

test.each([
  ['missing association', { privateRoadAssociation: undefined }],
  ['empty association', { privateRoadAssociation: '' }],
  ['blank association', { privateRoadAssociation: '  ' }],
  ['duplicate ID', { visitId: 'return' }],
  ['blank ID', { visitId: ' ' }],
] as const)('withholds the list and consent for a %s', (_, change) => {
  const view = (ordered: VerifiedVisit[]) => <RouteConfirmation journey={route([way])} verifiedVisits={ordered} />
  const { rerender } = render(view(visits))
  click(accept)
  click(confirm)
  rerender(view([{ ...visits[0], ...change } as VerifiedVisit, visits[1]!]))
  expect(screen.getByRole('alert').textContent).toContain(warning)
  expect(screen.queryByRole('list')).toBeNull()
  expect(screen.queryByRole('button')).toBeNull()
  expect(screen.queryByText('Route confirmed')).toBeNull()
  rerender(view(visits))
  expect(button(accept)).toBeTruthy()
})
