import AttributeOrderEditor from './AttributeOrderEditor'
import { useEffect, useRef, useState } from 'react'
import { fetchRecommendations } from './api'
import PrivateAccessAlert from './PrivateAccessAlert'
import { parse, Visits } from './StopReview'

// The fixed, synthetic HTTP fixture. Never use device coordinates here.
const sample = {
  origin: { latitude: 57, longitude: 11 },
  destination: { latitude: 57, longitude: 11.1 },
}

type State =
  | { kind: 'ready' | 'pending' | 'privateAccess' }
  | { kind: 'failed'; message: string }
  | { kind: 'done'; report: ReturnType<typeof parse> }

export default function SampleJourney() {
  const [order, setOrder] = useState<number[]>()
  const [minutes, setMinutes] = useState('')
  const [state, setState] = useState<State>({ kind: 'ready' })
  const active = useRef<AbortController | null>(null)
  useEffect(() => () => active.current?.abort(), [])

  async function compare() {
    active.current?.abort()
    const controller = new AbortController()
    active.current = controller
    setState({ kind: 'pending' })
    try {
      const result = await fetchRecommendations({ ...sample, attribute_order: order }, minutes, controller.signal)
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
        setState({ kind: 'failed', message: 'Could not reach the local sample service. Start it and try again.' })
      }
    }
  }

  return (
    <section aria-labelledby="sample-title" className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
      <div className="relative isolate overflow-hidden bg-teal-950 p-5 text-white">
        <svg aria-hidden="true" viewBox="0 0 135 100" className="absolute -right-2 -top-1 -z-10 w-32">
          <path d="M92 -5 76 25 144 64M142 19 107 35 73 85 10 92M6 3 81 44 108 105" fill="none" stroke="#28605b" strokeWidth="7" />
          <path d="M145 83H74C45 83 46 55 68 55H86C110 55 108 23 86 23H47" fill="none" stroke="#5eead4" strokeWidth="4" />
          <g fill="#facc15" stroke="#042f2e" strokeWidth="3">
            <circle cx="47" cy="23" r="7" /><circle cx="85" cy="55" r="7" /><circle cx="112" cy="83" r="7" />
          </g>
        </svg>
        <p className="text-xs font-semibold tracking-widest text-teal-200 uppercase">Local preview</p>
        <h2 id="sample-title" className="mt-1 text-xl font-semibold">Sample journey</h2>
        <p className="mt-6 text-sm text-teal-50">Compare routes on a simulated trip. The roads and zones are fictional.</p>
      </div>
      <div className="p-5">
        <form onSubmit={event => {
          event.preventDefault()
          void compare()
        }}>
          <AttributeOrderEditor value={order} onChange={next => {
            active.current?.abort()
            setOrder(next)
            setState({ kind: 'ready' })
          }} />
          <label htmlFor="minutes" className="block text-sm font-medium">Extra time in minutes</label>
          <div className="mt-2 flex flex-wrap gap-2">
            <input id="minutes" autoComplete="off" inputMode="decimal" required value={minutes}
              className="min-w-20 flex-1 rounded-lg border border-slate-400 px-3 py-2 focus:outline-2 focus:outline-teal-700"
              onChange={event => {
                active.current?.abort()
                setMinutes(event.target.value)
                setState({ kind: 'ready' })
              }} />
            <button disabled={state.kind === 'pending'} className="rounded-lg bg-teal-800 px-4 py-3 text-sm font-semibold text-white hover:bg-teal-900 disabled:opacity-70">
              {state.kind === 'pending' ? 'Comparing…' : 'Compare routes'}
            </button>
          </div>
        </form>
        {state.kind === 'privateAccess' && <PrivateAccessAlert />}
        {state.kind === 'failed' && <p className="mt-3 text-sm text-red-800" role="alert">{state.message}</p>}
        {state.kind === 'done' && <Visits report={state.report} />}
      </div>
    </section>
  )
}
