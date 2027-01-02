import { useId, useLayoutEffect, useRef, useState } from 'react'
import type { Journey, Point } from './journey'
import type { StopEditor } from './useStopEditor'
import RouteMap from './RouteMap'
import { ReserveWarning } from './ReserveChoice'

function coordinates(point: Point) {
  return [point.latitude, point.longitude]
}

function crossings(journey: Journey) {
  const keys = new Set<string>()
  journey.legs.forEach(({ warned, marked }, index) => {
    if (warned) keys.add(String(index))
    for (const { kind, osm_type, osm_id, from, to, at } of marked ?? []) {
      keys.add(JSON.stringify([index, kind, osm_type, osm_id, from, to, at && coordinates(at)]))
    }
  })
  return keys
}

type Step = 'review' | 'warning' | 'confirmed' | 'returned'

const action = 'min-h-11 w-full rounded-full px-4 py-2 text-sm font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#2256dd]'
const primary = action + ' bg-[#2256dd] text-white hover:bg-[#1946bc]'

// Presentation only. The caller must supply the complete server-verified sequence
// for this alternative. null means verified unaffected, never missing evidence.
type VisitZone = { id: number; name: string }
export type VerifiedVisit = {
  visitId: string
  stop: Point
  zones: readonly [VisitZone, ...VisitZone[]]
  privateRoadAssociation: string | null
  notices: readonly string[]
  reserve?: boolean
}

type ConfirmationProps = {
  journey: Journey
  editing?: boolean
  verifiedVisits?: readonly VerifiedVisit[]
  activeVisit?: number
  visitList?: React.Ref<HTMLOListElement>
  details?: React.Ref<HTMLElement>
  pending?: boolean
  unavailable?: boolean
  verify?: () => Promise<boolean>
  onConfirmed?: () => void
  update?: React.ReactNode
  readyTime?: React.ReactNode
  keptHeading?: (confirmed: boolean) => React.ReactNode
  zoneReview?: {
    zoneId: string
    heading: React.ReactNode
    member?: number
    onOverview: () => void
    onReview: () => void
    onKeep?: () => void
    reveal: () => void
  }
  onReject?: (zone: number) => void
  children?: React.ReactNode
}

const caution = 'This route includes private property. Please reconsider this route.'

function hasVisitEvidence(visits: readonly VerifiedVisit[]) {
  if (!Array.isArray(visits)) return false
  const ids = new Set<string>()
  for (const { visitId, privateRoadAssociation } of visits) {
    if (typeof visitId !== 'string' || !visitId.trim() || ids.has(visitId)) return false
    ids.add(visitId)
    if (privateRoadAssociation !== null &&
      (typeof privateRoadAssociation !== 'string' || !privateRoadAssociation.trim())) return false
  }
  return true
}

export function RouteConfirmation(props: ConfirmationProps) {
  const { journey, verifiedVisits } = props
  if (!journey.legs.some(leg => leg.warned)) return null

  // Validate before keying consent. JSON arrays serialize undefined as null.
  if (verifiedVisits !== undefined && !hasVisitEvidence(verifiedVisits)) {
    return (
      <p role="alert" className="mx-auto max-w-xl px-4 pb-3 text-sm font-medium">
        {caution} Stop information could not be verified.
      </p>
    )
  }

  // Reset both the prompt and consent even if a replacement uses the same road.
  const route = JSON.stringify([
    journey.placed_stop_indices,
    journey.locations.map(coordinates),
    journey.legs.map(leg => leg.shape.map(coordinates)),
    verifiedVisits?.map(({ visitId, stop, zones, privateRoadAssociation, notices, reserve }) =>
      [visitId, coordinates(stop), zones.map(({ id, name }) => [id, name]), privateRoadAssociation, notices, reserve]),
  ])
  return <PrivateReview key={route} {...props} />
}

function PrivateReview({ journey, editing, verifiedVisits, activeVisit, visitList, details, pending, unavailable, verify, onConfirmed, update, readyTime, keptHeading, zoneReview, onReject, children }: ConfirmationProps) {
  const warningId = useId()
  const warning = useRef<HTMLParagraphElement>(null)
  const visit = activeVisit === undefined ? undefined : verifiedVisits?.[activeVisit]
  const member = zoneReview?.member
  const focused = !unavailable && member !== undefined && visit?.zones[member]
  const overviewReject = !focused && onReject
  const current = crossings(journey)
  const [previous, setPrevious] = useState(current)
  const [step, setStep] = useState<Step>('review')

  useLayoutEffect(() => {
    // At extreme text sizes autofocus on Back may scroll past the warning.
    // Reveal it once when opening the prompt, never during a tap on a choice.
    if (step === 'warning') warning.current?.scrollIntoView?.({ block: 'nearest' })
  }, [step])

  async function confirm() {
    if (!pending && (!verify || await verify())) {
      setStep('confirmed')
      onConfirmed?.()
    }
  }

  // Reconcile before rendering actions so a new crossing can never inherit a decision.
  const added = [...current].some(key => !previous.has(key))
  if (added || previous.size !== current.size) {
    setPrevious(current)
    if (added || step !== 'confirmed') setStep('review')
  }

  return (
    <div className={verifiedVisits
      ? 'flex min-h-0 flex-1 flex-col gap-2 px-4 pb-[max(0.75rem,env(safe-area-inset-bottom))] wrap-anywhere [&>*:not(:first-child)]:shrink-0'
      : 'mx-auto max-h-[50dvh] w-full max-w-xl shrink-0 space-y-2 overflow-y-auto overscroll-contain px-4 pb-[max(0.75rem,env(safe-area-inset-bottom))]'}>
      {verifiedVisits && (
        <section ref={details} aria-label="Stops and route details" tabIndex={0}
          className="min-h-0 flex-1 overflow-y-auto overscroll-contain text-sm wrap-anywhere focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-[#2256dd]">
          {zoneReview?.heading}
          {readyTime}
          {step !== 'confirmed' && !focused && update}
          {verifiedVisits.length > 0 && <ol ref={visitList} aria-label="Route stops" className="space-y-2">
            {verifiedVisits.map(({ visitId, zones, privateRoadAssociation, notices, reserve }, index) => (
              <li key={visitId} aria-current={activeVisit === index}
                className="flex flex-wrap items-center gap-x-2 rounded-lg px-2 py-1 aria-current:bg-blue-50 aria-current:inset-ring-2 aria-current:inset-ring-[#2256dd]">
                {activeVisit === index && keptHeading?.(step === 'confirmed')}
                {activeVisit === index && focused && update && <div className="basis-full">{update}</div>}
                <p className="min-w-0 flex-1">
                  Stop {index + 1} · {reserve && 'Reserve · '}<span className="font-medium">{zones.length > 1 && overviewReject && step !== 'confirmed'
                    ? zones.length + ' zones' : zones.map(zone => zone.name).join(', ')}</span>{' '}
                  {privateRoadAssociation !== null && <span className="block text-sm text-slate-600">Requires private road</span>}
                </p>
                {overviewReject && step !== 'confirmed' && (zones.length === 1 ? (
                  <button type="button" disabled={pending} onClick={() => overviewReject(zones[0].id)}
                    aria-label={`Suggest another instead of ${zones[0].name} at stop ${index + 1}`}
                    className="min-h-11 rounded-full bg-[#f1f4f8] px-3 font-semibold text-[#2256dd] active:bg-blue-100 disabled:opacity-50">
                    Suggest another
                  </button>
                ) : (
                  <div className="grid min-w-0 basis-full gap-1 py-1">
                    {zones.map(({ id, name }, member) => (
                      <button key={id} type="button" disabled={pending} onClick={() => overviewReject(id)}
                        aria-label={`Suggest another instead of ${name} at stop ${index + 1} (${member + 1} of ${zones.length})`}
                        className="flex min-h-11 min-w-0 items-center justify-between gap-2 rounded-xl text-start wrap-anywhere active:bg-blue-100 disabled:opacity-50">
                        <span>{name} <span className="text-slate-600">({member + 1} of {zones.length})</span></span>
                        <span className="flex min-h-11 max-w-1/2 shrink-0 items-center rounded-full bg-[#f1f4f8] px-3 font-semibold text-[#2256dd]">Suggest another</span>
                      </button>
                    ))}
                  </div>
                ))}
                {reserve && <div className="basis-full"><ReserveWarning /></div>}
                {notices.map((notice, i) => <p key={i} className="basis-full whitespace-pre-line">{notice}</p>)}
              </li>
            ))}
          </ol>}
          {focused && zoneReview && <button type="button" disabled={pending} onClick={zoneReview.onOverview}
            className={action + ' text-[#2256dd]'}>All zones</button>}
          {children}
        </section>
      )}
      <p ref={verifiedVisits ? warning : undefined} role="alert" id={warningId} className="bg-white text-sm font-medium leading-snug text-slate-800">
        {caution}
      </p>
      {unavailable ? (
        <p className="py-2 text-center font-semibold">This route can no longer be confirmed. Plan again.</p>
      ) : editing ? null : zoneReview ? (
        <div className={focused && onReject ? 'private-zone-actions grid grid-cols-2 gap-2 [&>button]:px-1' : undefined}
          onFocus={event => {
            // Moving the row between pointer down and up can cancel the tap.
            if (!event.target.matches(':focus-visible')) return
            zoneReview.reveal()
            event.target.scrollIntoView?.({ block: 'nearest' })
          }}>
          <button type="button" disabled={pending} aria-describedby={focused ? zoneReview.zoneId + ' ' + warningId : warningId}
            className={primary + ' disabled:opacity-50'}
            onKeyDown={event => {
              // Holding Enter must not keep the next zone automatically.
              if (event.key === 'Enter' && event.repeat) event.preventDefault()
            }}
            onClick={zoneReview.onKeep ?? zoneReview.onReview}>
            {zoneReview.onKeep ? 'Keep zone' : 'Review zones'}
          </button>
          {focused && visit && activeVisit !== undefined && member !== undefined && onReject && (
            <button type="button" disabled={pending} onClick={() => onReject(focused.id)}
              aria-label={`Suggest another instead of ${focused.name} at stop ${activeVisit + 1}` +
                (visit.zones.length > 1 ? ` (${member + 1} of ${visit.zones.length})` : '')}
              aria-describedby={warningId}
              className={action + ' bg-[#f1f4f8] text-[#2256dd] active:bg-blue-100 disabled:opacity-50'}>
              Suggest another
            </button>
          )}
        </div>
      ) : step === 'confirmed' ? (
        <p role="status" className="py-2 text-center font-semibold">Route confirmed</p>
      ) : step === 'warning' ? (
        <div className={verifiedVisits ? 'private-confirmation grid grid-cols-[1fr_2fr] gap-2 [&>button]:px-2' : 'grid gap-2 sm:grid-cols-[1fr_2fr]'} role="group" aria-label="Confirm route" aria-describedby={warningId}>
          <button type="button" autoFocus disabled={pending} className={primary} onClick={() => setStep('returned')}>
            Back to review
          </button>
          <button type="button" disabled={pending} aria-describedby={warningId} className={action + ' bg-[#efeff8] text-[#393555] hover:bg-[#e2e2f1] disabled:opacity-50'} onClick={confirm}>
            I confirm taking this route across private property
          </button>
        </div>
      ) : (
        <button type="button" disabled={pending} data-use-route autoFocus={step === 'returned'} aria-describedby={warningId} className={primary + ' disabled:opacity-50'} onClick={() => setStep('warning')}>
          Use this route
        </button>
      )}
    </div>
  )
}

function focusReview(heading: HTMLHeadingElement | null) {
  heading?.focus({ preventScroll: true })
  heading?.scrollIntoView?.({ block: 'nearest' })
}

export default function JourneyReview({ journey, onEdit, editor }: {
  journey: Journey; onEdit?: () => void; editor?: StopEditor
}) {
  const descriptionId = useId()
  return (
    <section aria-label="Driving route review" className="route-review fixed inset-0 z-50 flex flex-col overflow-y-auto bg-white text-[#112337]">
      <header className="drive-header flex shrink-0 items-center gap-3 px-3 pt-[calc(env(safe-area-inset-top)+0.375rem)] pb-1.5">
        <h3 ref={focusReview} tabIndex={-1} aria-describedby={descriptionId} className="sr-only">Driving route without recommended stops</h3>
        <p id={descriptionId} className="sr-only">Confirming this driving route cannot approve a withheld stop report.</p>
        {onEdit && (
          <button type="button" aria-label={editor?.editing ? 'Cancel placement' : 'Back to edit'} onClick={editor?.editing ? editor.cancel : onEdit} className="grid size-11 place-items-center rounded-full bg-[#f5f7f9] hover:bg-slate-200 focus-visible:outline-[#2256dd]">
            <svg aria-hidden="true" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M20 12H4m7-7-7 7 7 7" />
            </svg>
          </button>
        )}
        <span aria-hidden="true" className="text-lg leading-11 font-semibold tracking-tight">Driving route</span>
        {editor?.start}
      </header>
      <RouteMap journey={journey} {...editor?.map} />
      <div className="review-panel contents">
        {editor?.notices}
        <RouteConfirmation journey={journey} editing={editor?.editing} />
        {editor?.sheet}
      </div>
    </section>
  )
}
