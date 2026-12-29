import { useEffect, useRef, useState } from 'react'
import { fetchJourney, type Input, type Journey, type Placement, type Point } from './journey'
import { fetchRecommendations, fetchStoppingNotice, type RecommendationJourney } from './api'
import { parse, type Report } from './StopReview'

export type Trip = { input: Input; minutes: string; preferences?: RecommendationJourney }
type Draft = { moving?: number; slot: number; point?: Point; selecting: boolean; areaNotice?: boolean }
type Result = {
  journey?: Journey
  report?: ReturnType<typeof parse>
  placements: Placement[]
  areaNotices: Set<Placement>
  evidence: Point[]
  revision: number
}
export const stoppingNotice = 'We’re unsure whether you can stop here.'
const secondary = 'min-h-11 rounded-full bg-[#f1f4f8] px-4 text-sm font-semibold text-[#112337]'
const primary = 'min-h-12 flex-1 rounded-full bg-[#2256dd] px-4 py-2 text-sm font-semibold text-white disabled:opacity-50'

// The warning belongs to the car stop, even if several zones share a walk.
// Keep the original evidence across moves, but never send it as a candidate ID.
function uncertainPoints(report?: Report) {
  return report?.routes.flatMap((visits, i) => {
    const zones = report.routeInfo?.[i]?.map?.zones
    let index = 0
    return visits.flatMap(visit => {
      const stop = zones?.[index]?.stop
      index += 1 + (visit.additionalZones?.length ?? 0)
      return stop && visit.notices.includes(stoppingNotice) ? [stop] : []
    })
  }) ?? []
}

// Each gap is one possible insertion point, including gaps between
// driver placements on the same leg. Only vias increment wire "after".
function slots(trip: Trip, stops: Placement[], moving?: number) {
  const sequence = [{ name: 'Start', after: 0, index: 0 }]
  let index = 0
  for (let after = 0; after <= (trip.input.intermediates?.length ?? 0); after++) {
    if (after) sequence.push({ name: 'Via ' + after, after, index })
    while (index < stops.length && stops[index]!.after === after) {
      const i = index++
      if (i !== moving) sequence.push({ name: 'Your stop ' + (i + 1), after, index })
    }
  }
  return sequence.map(({ name, after, index }, i) => ({
    label: name + ' → ' + (sequence[i + 1]?.name ?? 'End'), after,
    insert: moving !== undefined && moving < index ? index - 1 : index,
  }))
}

export type StopEditor = ReturnType<typeof useStopEditor>

export default function useStopEditor(trip: Trip, report?: Report) {
  const [result, setResult] = useState<Result>()
  const [reviewPoints, setReviewPoints] = useState<Point[]>([])
  const [draft, setDraft] = useState<Draft>()
  const [status, setStatus] = useState<'idle' | 'pending' | 'private' | 'failed'>('idle')
  const active = useRef<AbortController | null>(null)
  useEffect(() => () => active.current?.abort(), [])
  const stops = result?.placements ?? []
  const uncertain = [...(result?.evidence ?? uncertainPoints(report)), ...reviewPoints]
  const unsure = (p: Point) => uncertain.some(q => q.latitude === p.latitude && q.longitude === p.longitude)
  const moving = draft?.moving
  const choices = slots(trip, stops, moving)
  const pending = status === 'pending'
  const point = draft?.point
  const selecting = draft?.selecting
  const preview = selecting ? point : undefined
  const checking = !!preview && draft?.areaNotice === undefined
  const name = moving === undefined ? 'Place stop' : 'Your stop ' + (moving + 1)

  useEffect(() => {
    if (!preview) return
    const controller = new AbortController()
    function finish(areaNotice: boolean) {
      if (controller.signal.aborted) return
      clearTimeout(timer)
      controller.abort()
      setDraft(current => current && current.point === preview ? { ...current, areaNotice } : current)
    }
    const timer = setTimeout(() => finish(true), 5000)
    void fetchStoppingNotice(preview, controller.signal).then(finish, () => finish(true))
    return () => {
      clearTimeout(timer)
      controller.abort()
    }
  }, [preview])

  function cancel() {
    active.current?.abort()
    setStatus('idle')
    setDraft(undefined)
  }

  async function confirm() {
    if (!draft || !selecting || !point || pending || checking) return
    const { after, insert } = choices[draft.slot]!
    const placements = stops.filter((_, i) => i !== moving)
    // Keep lookup results with the confirmed placement, separate from candidate
    // evidence and the exact fields sent to the route service.
    const areaNotices = new Set(placements.filter(stop => result?.areaNotices.has(stop)))
    const placement = { after, at: point, accessConfirmedAt: point }
    if (draft.areaNotice) areaNotices.add(placement)
    placements.splice(insert, 0, placement)
    const controller = new AbortController()
    active.current = controller
    setStatus('pending')
    try {
      const input = { ...trip.input, placements }
      const revision = (result?.revision ?? 0) + 1
      if (trip.preferences) {
        const response = await fetchRecommendations({ ...trip.preferences, placements }, trip.minutes, controller.signal)
        if (controller.signal.aborted) return
        if (response.privateAccess) {
          setStatus('private')
          return
        }
        if (!response.text) throw new Error('Missing recommendations')
        const fresh = parse(response.text, 'service', input)
        if (!fresh.routeInfo?.length || fresh.routeInfo.some(info => !info.map)) throw new Error('Missing map')
        const evidence = [...uncertain, ...uncertainPoints(fresh).filter(p => !unsure(p))]
        setResult({ report: fresh, placements, areaNotices, evidence, revision })
        setReviewPoints([])
      } else {
        const journey = await fetchJourney(input, controller.signal, trip.minutes)
        if (controller.signal.aborted) return
        setResult({ journey, placements, areaNotices, evidence: uncertain, revision })
      }
      setDraft(undefined)
      setStatus('idle')
    } catch {
      if (!controller.signal.aborted) setStatus('failed')
    }
  }

  const previewWarns = preview && (unsure(preview) || draft?.areaNotice)
  const uncertainStops = stops.flatMap((s, i) => {
    if (i === moving && previewWarns && preview.latitude === s.at.latitude && preview.longitude === s.at.longitude) return []
    return unsure(s.at) || result?.areaNotices.has(s) ? ['Your stop ' + (i + 1)] : []
  })
  return {
    result,
    // Keep the original warning even after another suggestion or undo.
    // A warning is evidence about a car point, never a request to stop.
    rememberReview(next: Report) {
      const added = uncertainPoints(next).filter(p => !unsure(p))
      if (added.length) setReviewPoints(points => [...points, ...added])
    },
    revision: result?.revision ?? 0,
    cancel,
    editing: !!draft,
    start: !draft && (
      <button type="button" className="ml-auto min-h-11 shrink-0 rounded-full px-2 text-sm font-semibold text-[#2256dd] active:bg-blue-50"
        onClick={() => setDraft({ selecting: true, slot: choices.length - 1 })}>Place stop</button>
    ),
    map: {
      preview,
      onPick: selecting && !pending ? ({ latitude, longitude }: Point) => {
        if (point?.latitude === latitude && point.longitude === longitude) return
        setStatus('idle')
        setDraft({ ...draft!, point: { latitude, longitude }, areaNotice: undefined })
      } : undefined,
      onPlaced: !draft ? (index: number) => {
        const stop = stops[index]!
        setDraft({ moving: index, selecting: false, point: stop.at, slot: stop.after + index })
      } : undefined,
    },
    notices: uncertainStops.length > 0 && (
      <div className="mx-auto w-full max-w-xl px-4 py-2 text-sm" role="status">
        <span className="font-semibold">{uncertainStops.join(', ')} · </span>{stoppingNotice}
      </div>
    ),
    sheet: draft && (
      <section aria-label="Your stop" onKeyDown={e => { if (e.key === 'Escape') cancel() }}
        className="mx-auto max-h-[44dvh] w-full max-w-xl shrink-0 space-y-2 overflow-y-auto overscroll-contain bg-white px-4 pt-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
        <div className="flex items-center justify-between gap-2">
          <h3 className="font-semibold">{selecting && moving !== undefined ? 'Move your stop ' + (moving + 1) : name}</h3>
          <button type="button" onClick={cancel} className="min-h-11 px-2 text-sm font-semibold text-[#2256dd]">Cancel</button>
        </div>
        {selecting && !point && <p className="text-sm">{report ? 'Tap the map or a zone to pick its car stop.' : 'Tap the map to choose a point.'}<span className="sr-only"> Press Enter on the map to pick its centre.</span></p>}
        {point && <p className="text-sm tabular-nums text-slate-600" aria-live="polite">{point.latitude.toFixed(6)}, {point.longitude.toFixed(6)}</p>}
        {previewWarns && <p role="status" className="text-sm font-medium">{stoppingNotice}</p>}
        {selecting && choices.length > 1 && <label className="flex items-center gap-3 text-sm font-medium">
          Visit between
          <select aria-label="Visit between" value={draft.slot} disabled={pending}
            className="min-h-11 min-w-0 flex-1 rounded-xl bg-slate-100 px-2"
            onChange={event => {
              const slot = Number(event.target.value)
              setStatus('idle')
              setDraft(current => current && { ...current, slot })
            }}>
            {choices.map((choice, i) => <option key={i} value={i}>{choice.label}</option>)}
          </select>
        </label>}
        {status === 'private' && <p role="alert" className="text-sm">This route crosses private property. Please reconsider the stop. Your previous route is unchanged.</p>}
        {status === 'failed' && <p role="alert" className="text-sm">Couldn’t update the route. Your previous route is unchanged.</p>}
        {!selecting && <button type="button" className={secondary + ' w-full'}
          onClick={() => setDraft({ ...draft, selecting: true, point: undefined })}>Move stop</button>}
        {selecting && point && <>
          {report && <p className="text-sm text-slate-600">Zones and extra time will be recalculated.</p>}
          <button type="button" onClick={confirm} disabled={pending || checking} aria-busy={checking} className={primary + ' w-full'}>
            {pending ? 'Checking drive…' : 'Confirm access and add stop'}
          </button>
        </>}
      </section>
    ),
  }
}
