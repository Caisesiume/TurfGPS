import { type Ref, useEffect, useRef, useState } from 'react'
import AttributeOrderEditor from './AttributeOrderEditor'
import { apiBaseUrl, fetchRecommendations } from './api'
import { parse, Visits } from './StopReview'

type State =
  | { kind: 'ready' | 'pending' }
  | { kind: 'failed'; message: string }
  | { kind: 'done'; report: ReturnType<typeof parse> }

function Field({ label, name, optional = false, ref }: {
  label: string; name: string; optional?: boolean; ref?: Ref<HTMLInputElement>
}) {
  return (
    <label className="block min-w-0 text-sm font-medium">
      {label}
      <input ref={ref} name={name} required={!optional} inputMode={optional || name === 'minutes' ? 'decimal' : 'text'}
        className="mt-1 block w-full min-w-0 rounded-lg border border-slate-400 px-3 py-2 text-base focus:outline-2 focus:outline-teal-700" />
    </label>
  )
}

function decimal(raw: string) {
  const value = raw.trim().replace(',', '.')
  return /^[+-]?(?:\d+(?:\.\d+)?|\.\d+)$/.test(value) ? Number(value) : NaN
}

export default function LiveJourney() {
  const [order, setOrder] = useState<number[]>()
  const [state, setState] = useState<State>({ kind: 'ready' })
  const active = useRef<AbortController | null>(null)
  const minutes = useRef<HTMLInputElement>(null)
  useEffect(() => () => active.current?.abort(), [])

  function invalidate() {
    active.current?.abort()
    setState({ kind: 'ready' })
  }

  useEffect(() => {
    // The back/forward cache can restore the entire form without a fresh mount.
    function onPageShow(event: PageTransitionEvent) {
      if (!event.persisted || !minutes.current) return
      minutes.current.value = ''
      invalidate()
    }
    window.addEventListener('pageshow', onPageShow)
    return () => window.removeEventListener('pageshow', onPageShow)
  }, [])

  async function plan(data: FormData) {
    active.current?.abort()
    const field = (name: string) => String(data.get(name) ?? '').trim()
    const limit = (name: string) => field(name) ? decimal(field(name)) : undefined
    const point = (name: string) => ({
      latitude: decimal(field(name + 'Latitude')),
      longitude: decimal(field(name + 'Longitude')),
    })
    const origin = point('origin')
    const destination = point('destination')
    if (![origin, destination].every(p => Math.abs(p.latitude) <= 90 && Math.abs(p.longitude) <= 180)) {
      setState({ kind: 'failed', message: 'Enter latitudes from −90 to 90 and longitudes from −180 to 180 in decimal degrees.' })
      return
    }
    if (!order) {
      setState({ kind: 'failed', message: 'Select “Use my attribute order” and review all ranks before planning.' })
      return
    }

    const controller = new AbortController()
    active.current = controller
    setState({ kind: 'pending' })
    try {
      const result = await fetchRecommendations({
        origin, destination, attribute_order: order,
        max_walk_metres: limit('max_walk_metres'),
        max_gain_metres: limit('max_gain_metres'),
        max_gradient: limit('max_gradient'),
      }, field('minutes'), controller.signal)
      if (controller.signal.aborted) return
      if (result.text === undefined) {
        setState({ kind: 'failed', message: result.error })
        return
      }
      try {
        setState({ kind: 'done', report: parse(result.text, 'service') })
      } catch {
        setState({ kind: 'failed', message: 'The service returned an invalid report.' })
      }
    } catch {
      if (!controller.signal.aborted) {
        setState({ kind: 'failed', message: 'Could not reach the journey service. Try again.' })
      }
    }
  }

  return (
    <section aria-labelledby="live-title" className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
      <h2 id="live-title" className="text-xl font-semibold">Real journey</h2>
      <p className="mt-1 text-sm text-slate-600">
        Enter decimal degrees. Planning sends your coordinates and preferences to <span className="wrap-anywhere">{new URL(apiBaseUrl).host}</span>. TurfGPS does not request your device location.
      </p>
      <form className="mt-4 space-y-4" autoComplete="off" method="post" onChange={invalidate}
        onSubmit={event => {
          event.preventDefault()
          void plan(new FormData(event.currentTarget))
        }}>
        {['Origin', 'Destination'].map(place => (
          <div key={place} className="grid gap-3 [grid-template-columns:repeat(auto-fit,minmax(min(100%,8.5rem),1fr))]">
            <Field label={place + ' latitude'} name={place.toLowerCase() + 'Latitude'} />
            <Field label={place + ' longitude'} name={place.toLowerCase() + 'Longitude'} />
          </div>
        ))}
        <Field ref={minutes} label="Extra time in minutes" name="minutes" />
        <fieldset className="min-w-0 space-y-3">
          <legend className="font-semibold">Walking limits (optional)</legend>
          <Field label="Maximum walk (metres)" name="max_walk_metres" optional />
          <Field label="Maximum gain (metres)" name="max_gain_metres" optional />
          <Field label="Maximum gradient (ratio)" name="max_gradient" optional />
          <p className="text-sm text-slate-600">Distance is one way. Gain includes the return. Enter 0.08 for an 8% gradient.</p>
        </fieldset>
        <div>
          <h3 className="font-semibold">Attribute order (required)</h3>
          <AttributeOrderEditor value={order} onChange={next => {
            invalidate()
            setOrder(next)
          }} />
        </div>
        <button disabled={state.kind === 'pending'} className="w-full rounded-lg bg-teal-800 px-4 py-3 font-semibold text-white hover:bg-teal-900 disabled:opacity-70">
          {state.kind === 'pending' ? 'Planning…' : 'Plan journey'}
        </button>
      </form>
      <p className="sr-only" aria-live="polite">
        {state.kind === 'pending' && 'Planning journey…'}
        {state.kind === 'done' && 'Journey report ready below.'}
      </p>
      {state.kind === 'failed' && <p role="alert" className="mt-3 text-sm text-red-800">{state.message}</p>}
      {state.kind === 'done' && <>
        {state.report.routes.some(stops => stops.length > 0) && (
          <p className="mt-4 text-sm text-slate-600">Manoeuvre times are estimates. Slowing down and rejoining traffic may take longer.</p>
        )}
        <Visits report={state.report} />
      </>}
    </section>
  )
}
