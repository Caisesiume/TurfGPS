import { useId, useState } from 'react'
import type { Journey, Point } from './journey'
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

const action = 'min-h-12 w-full rounded-xl px-4 py-3 text-sm font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-900'

function PrivateReview({ journey }: { journey: Journey }) {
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
    <>
      <p role="alert" id={warningId} className="sticky top-1 z-10 rounded-xl border-l-4 border-amber-700 bg-amber-100 px-4 py-3 font-semibold leading-snug text-amber-950">
        This route includes private property. Please reconsider this route.
      </p>
      <RouteMap journey={journey} />
      {step === 'confirmed' ? (
        <p role="status" className="text-center font-semibold text-teal-900">Route confirmed</p>
      ) : step === 'warning' ? (
        <div className="space-y-2" role="group" aria-label="Confirm route" aria-describedby={warningId}>
          <button type="button" autoFocus className={action + ' bg-teal-900 text-white hover:bg-teal-800'} onClick={() => setStep('returned')}>
            Back to review
          </button>
          <button type="button" aria-describedby={warningId} className={action + ' border border-amber-800 text-amber-950 hover:bg-amber-50'} onClick={() => setStep('confirmed')}>
            I confirm taking this route across private property
          </button>
        </div>
      ) : (
        <button type="button" autoFocus={step === 'returned'} aria-describedby={warningId} className={action + ' bg-teal-900 text-white hover:bg-teal-800'} onClick={() => setStep('warning')}>
          Use this route
        </button>
      )}
    </>
  )
}

export default function JourneyReview({ journey }: { journey: Journey }) {
  const warned = journey.legs.some(leg => leg.warned)
  // A different itinerary or driven path starts a new review, even with identical markings.
  const route = JSON.stringify([journey.locations.map(coordinates), journey.legs.map(leg => leg.shape.map(coordinates))])
  return (
    <section aria-label="Driving route review" className="space-y-3 rounded-2xl border border-slate-200 bg-white p-3 shadow-sm">
      {warned ? <PrivateReview key={route} journey={journey} /> : <RouteMap journey={journey} />}
    </section>
  )
}
