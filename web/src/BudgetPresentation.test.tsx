import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import SampleJourney from './SampleJourney'
import LiveJourney from './LiveJourney'

// FR-041 uses FR-040's interior examples from service/cmd/turfgps/budget_range_test.go.
const low = 673.125 / 60
const high = 10387.875 / 60
const middle = (low + high) / 2

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

async function presentation(minutes: number, live: boolean) {
  const value = String(minutes)
  const alert = vi.fn()
  const confirm = vi.fn(() => true)
  // Hold the response so route disclosures cannot affect the input comparison.
  const request = vi.fn(() => new Promise<Response>(() => {}))
  vi.stubGlobal('alert', alert)
  vi.stubGlobal('confirm', confirm)
  vi.stubGlobal('fetch', request)
  const { unmount } = render(live ? <LiveJourney /> : <SampleJourney />)
  if (live) {
    const edit = (name: string, value: string) => fireEvent.change(screen.getByLabelText(name), { target: { value } })
    edit('Origin latitude', '59')
    edit('Origin longitude', '17.99')
    edit('Destination latitude', '59')
    edit('Destination longitude', '18.01')
    fireEvent.click(screen.getByLabelText('Use my attribute order'))
  }
  const field = screen.getByLabelText<HTMLInputElement>('Extra time in minutes')
  const normalize = (text: string) => text.replaceAll(value, '<minutes>')
  function observe() {
    return {
      copy: normalize(document.body.textContent ?? ''),
      validation: normalize(field.validationMessage),
      invalid: field.getAttribute('aria-invalid'),
      alerts: screen.queryAllByRole('alert').map(node => normalize(node.textContent ?? '')),
      dialogs: [...screen.queryAllByRole('dialog'), ...screen.queryAllByRole('alertdialog')]
        .map(node => normalize(node.textContent ?? '')),
      nativeAlerts: alert.mock.calls.map(args => normalize(String(args))),
      confirmations: confirm.mock.calls.map(args => normalize(String(args))),
      requests: request.mock.calls.length,
    }
  }

  fireEvent.focus(field)
  fireEvent.change(field, { target: { value } })
  const entered = observe()
  fireEvent.blur(field)
  const blurred = observe()
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name: live ? 'Plan journey' : 'Compare routes' }))
  })
  const submitted = observe()
  unmount()
  return { entered, blurred, submitted }
}

for (const live of [true, false]) {
  test.each([{ end: 'low', value: low }, { end: 'high', value: high }])(`${live ? 'live' : 'sample'} $end budget carries the same cautions and confirmations as the middle`, async ({ value }) => {
    const reference = await presentation(middle, live)
    expect(await presentation(value, live)).toEqual(reference)
  })
}
