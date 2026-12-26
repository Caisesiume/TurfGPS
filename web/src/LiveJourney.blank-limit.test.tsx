import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'
import LiveJourney from './LiveJourney'

afterEach(cleanup)

function minutes() {
  return screen.getByLabelText<HTMLInputElement>('Extra time in minutes')
}

test('opens without an allowance and keeps edits during the same journey', () => {
  const view = render(<LiveJourney />)
  expect(minutes().value).toBe('')
  expect(minutes().form?.getAttribute('autocomplete')).toBe('off')
  fireEvent.change(minutes(), { target: { value: 'current edit' } })
  fireEvent(window, new PageTransitionEvent('pageshow', { persisted: false }))
  fireEvent.click(screen.getByLabelText('Use my attribute order'))
  expect(minutes().value).toBe('current edit')

  view.unmount()
  render(<LiveJourney />)
  expect(minutes().value).toBe('')
})

test('drops retained extra time when history restores the live planner without remounting', () => {
  render(<LiveJourney />)
  minutes().value = 'retained edit'
  expect(new FormData(minutes().form!).get('minutes')).toBe('retained edit')
  fireEvent(window, new PageTransitionEvent('pageshow', { persisted: true }))
  expect(minutes().value).toBe('')
  expect(new FormData(minutes().form!).get('minutes')).toBe('')
})
