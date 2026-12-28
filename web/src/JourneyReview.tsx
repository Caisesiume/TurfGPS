import { useId, useState } from 'react'
import type { Journey, Point } from './journey'
import type { StopEditor } from './useStopEditor'
import RouteMap from './RouteMap'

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

function PrivateReview({ journey, editing }: { journey: Journey; editing?: boolean }) {
  const warningId = useId()
  const current = crossings(journey)
  const [previous, setPrevious] = useState(current)
  const [step, setStep] = useState<Step>('review')

  // Reconcile before rendering actions so a new crossing can never inherit a decision.
  const added = [...current].some(key => !previous.has(key))
  if (added || previous.size !== current.size) {
    setPrevious(current)
    if (added || step !== 'confirmed') setStep('review')
  }

  return (
    <div className="mx-auto max-h-[50dvh] w-full max-w-xl shrink-0 space-y-2 overflow-y-auto overscroll-contain px-4 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
      <p role="alert" id={warningId} className="bg-white text-sm font-medium leading-snug text-slate-800">
        This route includes private property. Please reconsider this route.
      </p>
      {editing ? null : step === 'confirmed' ? (
        <p role="status" className="py-2 text-center font-semibold">Route confirmed</p>
      ) : step === 'warning' ? (
        <div className="grid gap-2 sm:grid-cols-[1fr_2fr]" role="group" aria-label="Confirm route" aria-describedby={warningId}>
          <button type="button" autoFocus className={primary} onClick={() => setStep('returned')}>
            Back to review
          </button>
          <button type="button" aria-describedby={warningId} className={action + ' bg-[#efeff8] text-[#393555] hover:bg-[#e2e2f1]'} onClick={() => setStep('confirmed')}>
            I confirm taking this route across private property
          </button>
        </div>
      ) : (
        <button type="button" autoFocus={step === 'returned'} aria-describedby={warningId} className={primary} onClick={() => setStep('warning')}>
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
  const warned = journey.legs.some(leg => leg.warned)
  // A different itinerary or driven path starts a new review, even with identical markings.
  const route = JSON.stringify([journey.placed_stop_indices, journey.locations.map(coordinates), journey.legs.map(leg => leg.shape.map(coordinates))])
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
        {warned && <PrivateReview key={route} journey={journey} editing={editor?.editing} />}
        {editor?.sheet}
      </div>
    </section>
  )
}
