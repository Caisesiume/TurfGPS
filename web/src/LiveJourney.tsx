import { type Ref, useEffect, useLayoutEffect, useRef, useState } from 'react'
import AttributeOrderEditor from './AttributeOrderEditor'
import { apiBaseUrl, fetchRecommendations, seconds } from './api'
import { fetchJourney, type Journey } from './journey'
import JourneyReview from './JourneyReview'
import PrivateAccessAlert from './PrivateAccessAlert'
import { parse, Visits } from './StopReview'

type State =
  | { kind: 'ready' | 'pending' | 'reviewing' | 'privateAccess' }
  | { kind: 'driving'; journey: Journey }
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

function Coordinates({ place, name }: { place: string; name: string }) {
  return (
    <div className="grid gap-3 [grid-template-columns:repeat(auto-fit,minmax(min(100%,8.5rem),1fr))]">
      <Field label={place + ' latitude'} name={name + 'Latitude'} />
      <Field label={place + ' longitude'} name={name + 'Longitude'} />
    </div>
  )
}

const rowButton = 'min-h-11 rounded-lg border border-slate-400 px-3 text-sm font-medium hover:bg-slate-100 focus:outline-2 focus:outline-teal-700 disabled:opacity-50'

function decimal(raw: string) {
  const value = raw.trim().replace(',', '.')
  return /^[+-]?(?:\d+(?:\.\d+)?|\.\d+)$/.test(value) ? Number(value) : NaN
}

function focusResult(element: HTMLElement | null) {
  element?.focus({ preventScroll: true })
  element?.scrollIntoView?.({ block: 'start' })
}

export default function LiveJourney() {
  const [order, setOrder] = useState<number[]>()
  const [state, setState] = useState<State>({ kind: 'ready' })
  const [rows, setRows] = useState<number[]>([])
  const nextId = useRef(0)
  const form = useRef<HTMLFormElement>(null)
  const focusAfterEdit = useRef<string | null>(null)
  const active = useRef<AbortController | null>(null)
  const minutes = useRef<HTMLInputElement>(null)
  useEffect(() => () => active.current?.abort(), [])

  useLayoutEffect(() => {
    if (!focusAfterEdit.current) return
    const input = form.current?.elements.namedItem(focusAfterEdit.current)
    if (input instanceof HTMLInputElement) input.focus()
    focusAfterEdit.current = null
  }, [rows])

  function updateRows(next: number[], index: number) {
    invalidate()
    const id = next[index] ?? next[index - 1]
    focusAfterEdit.current = id === undefined ? 'destinationLatitude' : 'via' + id + 'Latitude'
    setRows(next)
  }

  function move(id: number, index: number) {
    const next = rows.filter(row => row !== id)
    next.splice(index, 0, id)
    updateRows(next, index)
  }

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

  async function plan(data: FormData, action: 'driving' | 'stops') {
    active.current?.abort()
    const field = (name: string) => String(data.get(name) ?? '').trim()
    const limit = (name: string) => field(name) ? decimal(field(name)) : undefined
    const point = (name: string) => ({
      latitude: decimal(field(name + 'Latitude')),
      longitude: decimal(field(name + 'Longitude')),
    })
    const origin = point('origin')
    const intermediates = rows.map(id => point('via' + id))
    const destination = point('destination')
    if (![origin, ...intermediates, destination].every(p => Math.abs(p.latitude) <= 90 && Math.abs(p.longitude) <= 180)) {
      setState({ kind: 'failed', message: 'Enter latitudes from −90 to 90 and longitudes from −180 to 180 in decimal degrees.' })
      return
    }
    const extraTime = field('minutes')
    if (action === 'driving' && !seconds(extraTime)) {
      setState({ kind: 'failed', message: 'Enter a positive number of minutes.' })
      return
    }

    const controller = new AbortController()
    active.current = controller
    if (action === 'driving') {
      setState({ kind: 'reviewing' })
      try {
        const journey = await fetchJourney({ origin, intermediates, destination }, controller.signal, extraTime)
        if (!controller.signal.aborted) setState({ kind: 'driving', journey })
      } catch {
        if (!controller.signal.aborted) {
          setState({ kind: 'failed', message: 'Could not show a driving route. Check the locations and try again.' })
        }
      }
      return
    }

    if (!order) {
      setState({ kind: 'failed', message: 'Select “Use my attribute order” and review all ranks before planning.' })
      return
    }

    setState({ kind: 'pending' })
    try {
      const result = await fetchRecommendations({
        origin, intermediates, destination, attribute_order: order,
        max_walk_metres: limit('max_walk_metres'),
        max_gain_metres: limit('max_gain_metres'),
        max_gradient: limit('max_gradient'),
      }, extraTime, controller.signal)
      if (controller.signal.aborted) return
      if (result.privateAccess) {
        setState({ kind: 'privateAccess' })
        return
      }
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
        Enter decimal degrees. Both actions send your coordinates and extra time to <span className="wrap-anywhere">{new URL(apiBaseUrl).host}</span>. Only stop planning sends your walking limits and attribute order. TurfGPS does not request your device location.
      </p>
      <form ref={form} className="mt-4 space-y-4" autoComplete="off" method="post" onChange={invalidate} onInvalid={invalidate}
        onSubmit={event => event.preventDefault()}>
        <Coordinates place="Origin" name="origin" />
        {rows.map((id, index) => {
          const number = index + 1
          return (
            <fieldset key={id} className="min-w-0 space-y-2 rounded-lg border border-slate-200 px-3 pb-3">
              <legend className="font-semibold">Intermediate {number}</legend>
              <Coordinates place={'Intermediate ' + number} name={'via' + id} />
              <div className="flex flex-wrap gap-2">
                <button type="button" className={rowButton} disabled={index === 0}
                  aria-label={`Move intermediate ${number} up`} onClick={() => move(id, index - 1)}>Move up</button>
                <button type="button" className={rowButton} disabled={number === rows.length}
                  aria-label={`Move intermediate ${number} down`} onClick={() => move(id, index + 1)}>Move down</button>
                <button type="button" className={rowButton} aria-label={`Remove intermediate ${number}`}
                  onClick={() => updateRows(rows.filter(row => row !== id), index)}>Remove</button>
              </div>
            </fieldset>
          )
        })}
        <button type="button" className={rowButton} onClick={() => updateRows([...rows, nextId.current++], rows.length)}>
          Add intermediate destination
        </button>
        <Coordinates place="Destination" name="destination" />
        <Field ref={minutes} label="Extra time in minutes" name="minutes" />
        <div>
          <button type="button" disabled={state.kind === 'reviewing'} aria-describedby="driving-help"
            className="w-full rounded-lg border-2 border-teal-800 px-4 py-3 font-semibold text-teal-900 hover:bg-teal-50 focus:outline-2 focus:outline-teal-700 disabled:opacity-70"
            onClick={event => {
              if (event.currentTarget.form) void plan(new FormData(event.currentTarget.form), 'driving')
            }}>
            {state.kind === 'reviewing' ? 'Loading driving route…' : 'Review driving route'}
          </button>
          <p id="driving-help" className="mt-2 text-sm text-slate-600">
            Requires locations and extra time. You can skip the walking limits and attribute ranking.
          </p>
        </div>
        <h3 className="border-t border-slate-200 pt-4 font-semibold">Stop recommendations</h3>
        <fieldset className="min-w-0 space-y-3">
          <legend className="font-semibold">Walking limits (optional)</legend>
          <Field label="Maximum walk (metres)" name="max_walk_metres" optional />
          <Field label="Maximum gain (metres)" name="max_gain_metres" optional />
          <Field label="Maximum gradient (ratio)" name="max_gradient" optional />
          <p className="text-sm text-slate-600">Distance is one way. Gain includes the return. Enter 0.08 for an 8% gradient.</p>
        </fieldset>
        <div>
          <h3 className="font-semibold">Attribute order (required for stops)</h3>
          <AttributeOrderEditor value={order} onChange={next => {
            invalidate()
            setOrder(next)
          }} />
        </div>
        <button type="button" disabled={state.kind === 'pending'}
          className="w-full rounded-lg bg-teal-800 px-4 py-3 font-semibold text-white hover:bg-teal-900 disabled:opacity-70"
          onClick={event => {
            const planner = event.currentTarget.form
            if (planner?.reportValidity()) void plan(new FormData(planner), 'stops')
          }}>
          {state.kind === 'pending' ? 'Planning…' : 'Plan journey'}
        </button>
      </form>
      <p className="sr-only" aria-live="polite">
        {state.kind === 'reviewing' && 'Loading driving route…'}
        {state.kind === 'driving' && 'Driving route ready for review below.'}
        {state.kind === 'pending' && 'Planning journey…'}
        {state.kind === 'done' && 'Journey report ready below.'}
      </p>
      {state.kind === 'driving' && (
        <div className="mt-4">
          <h3 ref={focusResult} tabIndex={-1} className="scroll-mt-4 text-lg font-semibold">Driving route without recommended stops</h3>
          <p className="mb-3 text-sm text-slate-600">Confirming this driving route cannot approve a withheld stop report.</p>
          <JourneyReview journey={state.journey} />
        </div>
      )}
      {state.kind === 'privateAccess' && <PrivateAccessAlert />}
      {state.kind === 'failed' && <p ref={focusResult} tabIndex={-1} role="alert" className="mt-3 scroll-mt-4 text-sm text-red-800">{state.message}</p>}
      {state.kind === 'done' && <>
        {state.report.routes.some(stops => stops.length > 0) && (
          <p className="mt-4 text-sm text-slate-600">Manoeuvre times are estimates. Slowing down and rejoining traffic may take longer.</p>
        )}
        <Visits report={state.report} />
      </>}
    </section>
  )
}
