import { completeOrder } from './attributes'
import { journeyRequest, type Input, type Point } from './journey'

// Browser calls to the service.
//
// The base is fixed into the bundle at build time by `vite.config.ts`, under
// `resolveApiBaseUrl`'s rule: a malformed value fails the build; an unset one
// fails a Vercel build and otherwise falls back to the local service. So the
// output stays static files and nothing is looked up at runtime.
export const apiBaseUrl: string = import.meta.env.VITE_API_BASE_URL
const privateVisitMedia = 'application/vnd.turfgps.private-visits+json'
export const recommendationHeaders = {
  'Content-Type': 'application/json',
  Accept: 'application/vnd.turfgps.review+json, application/vnd.turfgps.route+json, application/json, application/vnd.turfgps.walk-distance+json, application/vnd.turfgps.zone-facts+json',
}

export const reserveMedia = 'application/vnd.turfgps.reserve+json'
export const privateReviewMedia = 'application/vnd.turfgps.private-review+json'
export const privateReviewHeaders = {
  ...recommendationHeaders,
  Accept: [recommendationHeaders.Accept, privateVisitMedia, privateReviewMedia].join(', '),
}

// Convert decimal minutes without rounding through a JS floating-point number.
export function seconds(minutes: string) {
  const raw = minutes.trim().replace(',', '.')
  if (!/^\d+(?:\.\d+)?$/.test(raw) || !/[1-9]/.test(raw)) return
  const scale = raw.split('.')[1]?.length ?? 0
  const digits = (BigInt(raw.replace('.', '')) * 60n).toString().padStart(scale + 1, '0')
  if (!scale) return digits
  const fraction = digits.slice(-scale).replace(/0+$/, '')
  return digits.slice(0, -scale) + (fraction ? '.' + fraction : '')
}

export type RecommendationJourney = Input & {
  attribute_order?: readonly number[]
  max_walk_metres?: number
  max_gain_metres?: number
  max_gradient?: number // absolute rise over run
}

export async function fetchStoppingNotice({ latitude, longitude }: Point, signal: AbortSignal) {
  const response = await fetch(`${apiBaseUrl}/stopping-notice`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ latitude, longitude }),
    signal, credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer',
  })
  if (response.status !== 200 || response.headers.get('Content-Type')?.split(';')[0] !== 'application/json') return true
  // Only an explicit false can clear this notice. Reject duplicate keys too.
  const text = await response.text()
  const data: unknown = JSON.parse(text)
  return text.split(':').length !== 2 || !data || typeof data !== 'object'
    || !('uncertain' in data) || data.uncertain !== false
}

export async function fetchRecommendations(journey: RecommendationJourney, minutes: string, signal: AbortSignal, privateVisits = false) {
  const { attribute_order, max_walk_metres, max_gain_metres, max_gradient } = journey
  if (attribute_order !== undefined && !completeOrder(attribute_order)) {
    return { error: 'Rank all eleven attributes exactly once.' }
  }
  if ([max_walk_metres, max_gain_metres, max_gradient].some(n => n !== undefined && (!Number.isFinite(n) || n < 0))) {
    return { error: 'Enter a finite, non-negative number for each walking limit.' }
  }
  const budget = seconds(minutes)
  if (!budget) return { error: 'Enter a positive number of minutes.' }
  // Append decimal seconds as a JSON number without losing precision.
  const fields = JSON.stringify({
    ...journeyRequest(journey).request,
    attribute_order, max_walk_metres, max_gain_metres, max_gradient,
  })
  const canReviewPrivate = privateVisits && !journey.placements?.length
  const response = await fetch(`${apiBaseUrl}/recommendations`, {
    method: 'POST',
    headers: canReviewPrivate ? privateReviewHeaders : recommendationHeaders,
    body: `${fields.slice(0, -1)},"additional_time_seconds":${budget}}`,
    signal, credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer',
  })
  if (response.status === 422) return { privateAccess: true as const }
  if (response.status === 503) return { error: 'Recommendations are unavailable. Please try again later.' }
  if (response.status === 504 || response.status === 408) return { error: 'The request timed out. Try again.' }
  if (!response.ok) return { error: 'Could not get recommendations. Check your input and try again.' }
  const media = response.headers.get('Content-Type')?.split(';')[0]
  if (canReviewPrivate && media === privateReviewMedia && response.status === 200) {
    return { text: await response.text(), privateVisits: 'review' as const }
  }
  if (canReviewPrivate && media === privateVisitMedia && response.status === 200) {
    return { text: await response.text(), privateVisits: true as const }
  }
  if (media !== 'application/json') {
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
