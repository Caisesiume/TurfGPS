import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import AttributeOrderEditor from './AttributeOrderEditor'
import { apiBaseUrl, fetchRecommendations, seconds, type RecommendationJourney } from './api'
import { fetchJourney, type Journey } from './journey'
import JourneyReview from './JourneyReview'
import RecommendedRoute from './RecommendedRoute'
import PrivateAccessAlert from './PrivateAccessAlert'
import useStopEditor, { type Trip } from './useStopEditor'
import { parse, Visits } from './StopReview'

type State =
  | { kind: 'ready' | 'pending' | 'reviewing' | 'privateAccess' }
  | { kind: 'driving'; journey: Journey; trip: Trip }
  | { kind: 'failed'; message: string }
  | { kind: 'done'; report: ReturnType<typeof parse>; trip: Trip }

const inputStyle = 'min-h-12 min-w-0 rounded-xl bg-white px-3 text-base tabular-nums placeholder:text-slate-500 focus:outline-2 focus:outline-[#2256dd]'
const rowButton = 'inline-flex min-h-11 min-w-11 items-center justify-center gap-2 rounded-full text-sm font-semibold text-[#2256dd] hover:bg-blue-50 disabled:opacity-40'

function Icon({ path }: { path: string }) {
  return (
    <svg aria-hidden="true" className="size-5 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d={path} />
    </svg>
  )
}

function Coordinates({ place, name, onEdit }: { place: string; name: string; onEdit: () => void }) {
  const latitude = useRef<HTMLInputElement>(null)
  const longitude = useRef<HTMLInputElement>(null)

  return (
    <div role="group" aria-label={place} className="relative min-w-0 pl-8">
      <p className="mb-2 text-sm font-semibold">{place}</p>
      <span aria-hidden="true" className="absolute top-0 left-0 grid size-5 place-items-center text-[#2256dd]">
        {name === 'destination'
          ? <Icon path="M20 10c0 5-8 12-8 12S4 15 4 10a8 8 0 1 1 16 0ZM15 10a3 3 0 1 1-6 0 3 3 0 1 1 6 0Z" />
          : <span className="size-3 rounded-full border-[3px] border-current bg-white" />}
      </span>
      <div className="grid grid-cols-2 gap-2" onPaste={event => {
        const text = event.clipboardData.getData('text/plain').trim()
        // A single decimal-comma value like 59,25 belongs in the focused field.
        if (/^[+-]?\d+,\d+$/.test(text)) return
        const pair = /^([+-]?\d+(?:\.\d+)?)\s*,\s*([+-]?\d+(?:\.\d+)?)$/.exec(text)
        if (!pair || !latitude.current || !longitude.current) return
        const [, lat, lon] = pair
        if (!lat || !lon || Math.abs(Number(lat)) > 90 || Math.abs(Number(lon)) > 180) return
        event.preventDefault()
        latitude.current.value = lat
        longitude.current.value = lon
        onEdit()
      }}>
        <input ref={latitude} required name={name + 'Latitude'} aria-label={place + ' latitude'} placeholder="Latitude" className={inputStyle} />
        <input ref={longitude} required name={name + 'Longitude'} aria-label={place + ' longitude'} placeholder="Longitude" className={inputStyle} />
      </div>
    </div>
  )
}

function WalkingLimit({ label, name }: { label: string; name: string }) {
  return (
    <label className="flex items-center justify-between gap-2 text-sm">
      {label}
      <input name={name} inputMode="decimal" className={inputStyle + ' w-24'} />
    </label>
  )
}

function decimal(raw: string) {
  const value = raw.trim().replace(',', '.')
  return /^[+-]?(?:\d+(?:\.\d+)?|\.\d+)$/.test(value) ? Number(value) : NaN
}

function focusResult(element: HTMLElement | null) {
  element?.focus({ preventScroll: true })
  element?.scrollIntoView?.({ block: 'start' })
}

function MapReview({ state, onEdit }: { state: Extract<State, { kind: 'driving' | 'done' }>; onEdit: () => void }) {
  const editor = useStopEditor(state.trip, state.kind === 'done' ? state.report : undefined)
  if (state.kind === 'driving') {
    return <JourneyReview journey={editor.result?.journey ?? state.journey} onEdit={onEdit} editor={editor} />
  }
  const report = editor.result?.report ?? state.report
  return <RecommendedRoute key={editor.revision} report={report} onEdit={onEdit} editor={editor} />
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
    const trip = { input: { origin, destination, intermediates }, minutes: extraTime }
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
        if (!controller.signal.aborted) setState({ kind: 'driving', journey, trip })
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
    const preferences: RecommendationJourney = {
      origin, intermediates, destination, attribute_order: order,
      max_walk_metres: limit('max_walk_metres'),
      max_gain_metres: limit('max_gain_metres'),
      max_gradient: limit('max_gradient'),
    }
    try {
      const result = await fetchRecommendations(preferences, extraTime, controller.signal, true)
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
        setState({ kind: 'done', trip: { ...trip, preferences }, report: parse(result.text, 'service', preferences, result.privateVisits) })
      } catch {
        setState({ kind: 'failed', message: 'The service returned an invalid report.' })
      }
    } catch {
      if (!controller.signal.aborted) {
        setState({ kind: 'failed', message: 'Could not reach the journey service. Try again.' })
      }
    }
  }

  const mapped = state.kind === 'done' && !!state.report.routeInfo?.[0]?.map
  const reviewing = state.kind === 'driving' || mapped
  const trigger = useRef<HTMLButtonElement | null>(null)
  useLayoutEffect(() => {
    if (!reviewing && trigger.current) {
      trigger.current.focus()
      trigger.current = null
    }
  }, [reviewing])

  return (
    <section aria-labelledby="live-title" className="mx-auto w-full max-w-lg text-[#112337]">
      <h2 id="live-title" className="sr-only">Real journey</h2>
      <form ref={form} inert={reviewing} autoComplete="off" method="post" onChange={invalidate} onInvalid={invalidate}
        onSubmit={event => event.preventDefault()}>
        <div className="mb-5 flex flex-wrap items-baseline justify-between gap-x-3">
          <h3 className="text-2xl font-bold tracking-tight">Your trip</h3>
          <p className="text-sm text-slate-600">Paste latitude, longitude from Maps</p>
        </div>
        <div>
          <Coordinates onEdit={invalidate} place="Origin" name="origin" />
          {rows.map((id, index) => {
            const number = index + 1
            return (
              <div key={id} className="mt-4">
                <Coordinates onEdit={invalidate} place={'Intermediate ' + number} name={'via' + id} />
                <div className="flex flex-wrap justify-end gap-1">
                  <button type="button" className={rowButton} disabled={index === 0}
                    aria-label={`Move intermediate ${number} up`} onClick={() => move(id, index - 1)}>
                    <Icon path="M12 20V4m-7 7 7-7 7 7" />
                  </button>
                  <button type="button" className={rowButton} disabled={number === rows.length}
                    aria-label={`Move intermediate ${number} down`} onClick={() => move(id, index + 1)}>
                    <Icon path="M12 4v16m-7-7 7 7 7-7" />
                  </button>
                  <button type="button" className={rowButton} aria-label={`Remove intermediate ${number}`}
                    onClick={() => updateRows(rows.filter(row => row !== id), index)}>
                    <Icon path="m6 6 12 12M6 18 18 6" />
                  </button>
                </div>
              </div>
            )
          })}
          <button type="button" className={rowButton + ' my-1 ml-8 pr-3'} aria-label="Add intermediate destination"
            onClick={() => updateRows([...rows, nextId.current++], rows.length)}>
            <Icon path="M12 5v14M5 12h14" /> Add waypoint
          </button>
          <Coordinates onEdit={invalidate} place="Destination" name="destination" />
        </div>
        <label className="my-5 flex items-center gap-3 font-semibold">
          <Icon path="M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 7v5l3 2" />
          Extra time in minutes
          <input ref={minutes} required name="minutes" inputMode="decimal" className={inputStyle + ' ml-auto w-24 text-center'} />
        </label>
        <h3 className="sr-only">Stop recommendations</h3>
        <details className="group border-y border-slate-200">
          <summary className="flex min-h-13 cursor-pointer list-none items-center gap-3 text-sm font-semibold">
            <Icon path="M4 7h3m4 0h9M4 17h9m4 0h3M7 4h4v6H7zM13 14h4v6h-4z" />
            Walking limits (optional)
            <span className="ml-auto group-open:rotate-180"><Icon path="m6 9 6 6 6-6" /></span>
          </summary>
          <div className="space-y-2 pb-4">
            <WalkingLimit label="Maximum walk (metres)" name="max_walk_metres" />
            <WalkingLimit label="Maximum gain (metres)" name="max_gain_metres" />
            <WalkingLimit label="Maximum gradient (ratio)" name="max_gradient" />
            <p className="text-sm text-slate-600">Distance is one way. Gain includes the return. Enter 0.08 for an 8% gradient.</p>
          </div>
        </details>
        <div className="pt-2">
          <AttributeOrderEditor requiredForStops value={order} onChange={next => {
            invalidate()
            setOrder(next)
          }} />
        </div>
        <p className="my-4 text-xs leading-5 text-slate-600">
          Both actions send coordinates and time to <span className="wrap-anywhere">{new URL(apiBaseUrl).host}</span>.
          Only planning sends walking limits and ranks. No device location requested.
        </p>
        <button type="button" disabled={state.kind === 'pending'}
          className="flex min-h-13 w-full items-center justify-center gap-3 rounded-full bg-[#2256dd] px-5 font-semibold text-white hover:bg-blue-800 disabled:opacity-70"
          onClick={event => {
            const planner = event.currentTarget.form
            if (planner?.reportValidity()) {
              trigger.current = event.currentTarget
              void plan(new FormData(planner), 'stops')
            }
          }}>
          {state.kind === 'pending' ? 'Planning…' : 'Plan journey'}
          <Icon path="M4 12h16m-7-7 7 7-7 7" />
        </button>
        <button type="button" disabled={state.kind === 'reviewing'} aria-describedby="driving-help"
          className={rowButton + ' mt-2 w-full bg-white'}
          onClick={event => {
            trigger.current = event.currentTarget
            if (event.currentTarget.form) void plan(new FormData(event.currentTarget.form), 'driving')
          }}>
          {state.kind === 'reviewing' ? 'Loading driving route…' : 'Review driving route'}
        </button>
        <p id="driving-help" className="sr-only">Requires locations and extra time. You can skip walking limits and ranking.</p>
      </form>
      <p className="sr-only" aria-live="polite">
        {state.kind === 'reviewing' && 'Loading driving route…'}
        {state.kind === 'driving' && 'Driving route ready for review.'}
        {state.kind === 'pending' && 'Planning journey…'}
        {state.kind === 'done' && 'Journey report ready.'}
      </p>
      {(state.kind === 'driving' || (state.kind === 'done' && mapped)) && <MapReview state={state} onEdit={invalidate} />}
      {state.kind === 'privateAccess' && <PrivateAccessAlert />}
      {state.kind === 'failed' && <p ref={focusResult} tabIndex={-1} role="alert" className="mt-3 scroll-mt-4 text-sm text-red-800">{state.message}</p>}
      {state.kind === 'done' && !mapped && <>
        {state.report.routes.some(stops => stops.length > 0) && (
          <p className="mt-4 text-sm text-slate-600">Manoeuvre times are estimates. Slowing down and rejoining traffic may take longer.</p>
        )}
        <Visits report={state.report} />
      </>}
    </section>
  )
}
