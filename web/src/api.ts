// Browser calls to the service.
//
// The base is fixed into the bundle at build time by `vite.config.ts`, under
// `resolveApiBaseUrl`'s rule: a malformed value fails the build; an unset one
// fails a Vercel build and otherwise falls back to the local service. So the
// output stays static files and nothing is looked up at runtime.
export const apiBaseUrl: string = import.meta.env.VITE_API_BASE_URL

// Convert decimal minutes without rounding through a JS floating-point number.
function seconds(minutes: string) {
  const raw = minutes.trim().replace(',', '.')
  if (!/^\d+(?:\.\d+)?$/.test(raw) || !/[1-9]/.test(raw)) return
  const scale = raw.split('.')[1]?.length ?? 0
  const digits = (BigInt(raw.replace('.', '')) * 60n).toString().padStart(scale + 1, '0')
  if (!scale) return digits
  const fraction = digits.slice(-scale).replace(/0+$/, '')
  return digits.slice(0, -scale) + (fraction ? '.' + fraction : '')
}

type Point = { latitude: number; longitude: number }
export async function fetchRecommendations(journey: { origin: Point; destination: Point }, minutes: string, signal: AbortSignal) {
  const budget = seconds(minutes)
  if (!budget) return { error: 'Enter a positive number of minutes.' }
  const origin = JSON.stringify(journey.origin)
  const destination = JSON.stringify(journey.destination)
  const response = await fetch(`${apiBaseUrl}/recommendations`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: `{"origin":${origin},"destination":${destination},"additional_time_seconds":${budget}}`,
    signal, credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer',
  })
  if (response.status === 422) return { error: 'This route needs private access review. No stops can be shown.' }
  if (response.status === 503) return { error: 'Recommendations are unavailable. Check that the local sample service is running.' }
  if (response.status === 504 || response.status === 408) return { error: 'The request timed out. Try again.' }
  if (!response.ok) return { error: 'Could not get recommendations. Check your input and try again.' }
  if (response.headers.get('Content-Type')?.split(';')[0] !== 'application/json') {
    return { error: 'The service returned an invalid report.' }
  }
  return { text: await response.text() }
}

// fetchServiceGreeting calls the service's root route, which answers text/plain.
// A plain GET with no custom header is a CORS simple request, so the browser
// sends it without a preflight.
export async function fetchServiceGreeting(signal?: AbortSignal): Promise<string> {
  const response = await fetch(`${apiBaseUrl}/`, { signal })
  if (!response.ok) {
    throw new Error(`service responded ${response.status}`)
  }
  return (await response.text()).trim()
}
