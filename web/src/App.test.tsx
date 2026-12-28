import { afterEach, expect, test, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import App from './App'
import { apiBaseUrl } from './api'
import { LOCAL_SERVICE } from './apiBaseUrl'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function stubFetch(implementation: typeof fetch) {
  const spy = vi.fn(implementation)
  vi.stubGlobal('fetch', spy)
  return spy
}

test('calls the service at the absolute base URL fixed at build time', () => {
  const fetchSpy = stubFetch(async () => new Response('TurfGPS service\n'))

  render(<App />)

  expect(new URL(apiBaseUrl).protocol).toMatch(/^https?:$/)
  expect(fetchSpy.mock.calls[0]?.[0]).toBe(`${apiBaseUrl}/`)
})

test('renders what the service answered', async () => {
  stubFetch(async () => new Response('TurfGPS service\n'))

  render(<App />)

  expect(await screen.findByText('TurfGPS service')).toBeDefined()
  expect(Boolean(screen.queryByText('Sample journey'))).toBe(import.meta.env.DEV && apiBaseUrl === LOCAL_SERVICE)
})

test('says the service could not be reached when the call fails, and keeps the error as detail', async () => {
  // What a browser throws for a refused cross-origin answer and a dead network
  // alike: `Failed to fetch` in Chromium, `Load failed` in WebKit.
  stubFetch(async () => {
    throw new TypeError('Failed to fetch')
  })

  render(<App />)

  fireEvent.click(screen.getByText('Menu'))
  fireEvent.click(screen.getByText('Service details'))
  expect((await screen.findByRole('status')).textContent).toBe('The service could not be reached.')
  expect(screen.getByText('Failed to fetch')).toBeDefined()
})

test('keeps secondary tools collapsed and returns focus to Menu on Escape', async () => {
  stubFetch(async () => new Response('Ready'))
  render(<App />)
  await screen.findByText('Ready')
  const toggle = screen.getByText('Menu')
  const menu = toggle.closest('details')
  expect(menu?.open).toBe(false)
  fireEvent.click(toggle)
  expect(menu?.open).toBe(true)
  const imports = screen.getByText('Import report')
  fireEvent.click(imports)
  expect(screen.getByLabelText('Open stop notices')).toBeDefined()
  fireEvent.keyDown(imports, { key: 'Escape' })
  expect(menu?.open).toBe(false)
  expect(document.activeElement).toBe(toggle)
})
