import { useId, type ReactNode } from 'react'
import type { ReserveProposal } from './StopReview'
import { stoppingNotice } from './useStopEditor'

export function addedTime(seconds?: string) {
  if (!seconds) return 'Time unavailable'
  const [whole, fraction] = seconds.replace(/^-/, '').split('.')
  const minutes = Math.floor(Number(whole) / 60)
  const rest = Number(whole) % 60
  const sign = seconds.startsWith('-') ? '−' : seconds === '0' ? '' : '+'
  const parts = []
  if (minutes) parts.push(minutes + ' min')
  if (rest || fraction) parts.push(String(rest) + (fraction ? '.' + fraction : '') + ' s')
  return sign + (parts.join(' ') || '0 min')
}

export function ReserveWarning() {
  return <span className="block text-sm text-amber-950">Uncertain coordinates may affect capture. No firm stop time.</span>
}

export function ReserveRange({ range }: { range: { lower: string; upper: string } }) {
  return (
    <div role="status" className="text-sm wrap-anywhere text-amber-950">
      Extra time · <strong className="tabular-nums">{addedTime(range.lower)} to {addedTime(range.upper)}</strong>
      <span className="block">The upper bound includes all reserves. Time may vary.</span>
    </div>
  )
}

export function ReserveChoice({ proposal, onAccept, onDismiss, children }: {
  proposal: ReserveProposal; onAccept: () => void; onDismiss: () => void; children: ReactNode
}) {
  const hint = useId()
  const name = proposal.zone.name
  return (
    <>
      <div id={hint} tabIndex={-1} data-reserve-offer role="group" aria-label={'Optional reserve ' + name}>
        <p role="status">Zone removed. No timed replacement fits.</p>
        <strong>Optional reserve · {name}</strong>
        {proposal.privateVisit && proposal.privateVisit.mark !== null &&
          <span className="block text-sm text-slate-600">Requires private road</span>}
        <ReserveWarning />
        <p>{stoppingNotice}</p>
        <p>Widens the route time range by up to {addedTime(proposal.upperBoundSeconds)} (upper bound).</p>
      </div>
      <div className="flex flex-wrap gap-1">
        <button type="button" className="min-h-11 rounded-full bg-[#2256dd] px-3 font-semibold text-white"
          aria-label={'Accept reserve ' + name} aria-describedby={hint} onClick={onAccept}>Accept reserve</button>
        <button type="button" className="min-h-11 px-3 font-semibold" onClick={onDismiss}>Skip</button>
        {children}
      </div>
    </>
  )
}
