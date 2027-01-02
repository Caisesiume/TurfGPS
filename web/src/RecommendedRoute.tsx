import { useId, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { stoppingNotice, type StopEditor } from './useStopEditor'
import useZoneReview from './useZoneReview'
import { addedTime, ReserveChoice, ReserveRange, ReserveWarning } from './ReserveChoice'
import RouteMap from './RouteMap'
import { RouteConfirmation, type VerifiedVisit } from './JourneyReview'
import { attributes } from './attributes'
import type { MapZone, parse, RouteGeometry } from './StopReview'

type Report = ReturnType<typeof parse>
type Info = NonNullable<Report['routeInfo']>[number]
const action = 'min-h-12 rounded-full bg-[#2256dd] px-5 font-semibold text-white active:bg-blue-800'
const secondary = 'grid min-h-11 min-w-11 place-items-center rounded-full bg-[#f1f4f8] font-semibold'
// Intermediate steps retain focus while the panel resets to show the zone.
// Pin keyboard actions inside that panel without changing short-screen touch scrolling.
const navigation = 'flex bottom-0 has-[:focus-visible]:sticky bg-white py-1'

function SelectedZoneFacts({ facts }: { facts: MapZone['facts'] }) {
  if (!facts) return null
  const { takeoverPoints, pointsPerHour, typeId, additionalTimeSeconds } = facts
  const attribute = typeId === undefined ? undefined : attributes.get(typeId) ?? 'Type ' + typeId
  const time = additionalTimeSeconds === undefined ? undefined : addedTime(additionalTimeSeconds)
  return (
    <span className="block text-sm font-medium wrap-anywhere tabular-nums">
      <span aria-hidden="true">
        {takeoverPoints} pts · {pointsPerHour} pts/h{attribute && ' · ' + attribute}
          {time && <> · <span className="inline-block max-w-full wrap-anywhere">{time}</span></>}
      </span>
      <span className="sr-only">
        <span>{takeoverPoints} takeover {takeoverPoints === 1 ? 'point' : 'points'}</span>,{' '}
        <span>{pointsPerHour} {pointsPerHour === 1 ? 'point' : 'points'} per hour</span>
        {attribute && ', ' + attribute}
        {additionalTimeSeconds !== undefined && ', additional time ' + additionalTimeSeconds +
          (additionalTimeSeconds === '1' ? ' second' : ' seconds')}
      </span>
    </span>
  )
}

function walkDistance(metres: number) {
  if (metres < 1) return '<1 m'
  const rounded = Math.round(metres)
  return rounded < 1000 ? rounded + ' m' : rounded / 1000 + ' km'
}

function numberedStops(stops: Report['routes'][number]) {
  let next = 0
  return stops.map((stop, index) => {
    const first = next
    const count = 1 + (stop.additionalZones?.length ?? 0)
    next += count
    const zones = count === 1 ? `Zone ${first + 1}` : `Zones ${first + 1}–${next}`
    return { stop, first, count, label: `Stop ${index + 1} · ${zones}` }
  })
}

function RouteChooser({ report, route, disabled, onChoose }: {
  report: Report; route: number; disabled?: boolean; onChoose: (index: number) => void
}) {
  const title = useId()
  const trigger = useRef<HTMLButtonElement>(null)
  const dialog = useRef<HTMLDialogElement>(null)
  const [open, setOpen] = useState(false)

  function dismiss() {
    dialog.current!.close()
    setOpen(false)
    trigger.current!.focus()
  }

  return (
    <>
      <button ref={trigger} type="button" disabled={disabled} aria-label="Choose a route" aria-haspopup="dialog"
        className="flex min-h-11 items-center gap-2 rounded-full bg-[#f1f4f8] px-3 text-sm font-semibold disabled:opacity-50"
        onClick={() => {
          dialog.current!.showModal()
          setOpen(true)
        }}>
        Route {route + 1}
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
          <path d="m3 6 5 5 5-5" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </button>
      <dialog ref={dialog} aria-labelledby={title} onCancel={event => {
        event.preventDefault()
        dismiss()
      }} className="fixed inset-x-0 top-auto bottom-0 mx-auto max-h-[85dvh] w-full max-w-xl flex-col overflow-hidden rounded-t-3xl bg-white text-[#112337] shadow-xl open:flex backdrop:bg-slate-950/40">
        <div className="flex shrink-0 items-center justify-between gap-2 px-4 py-3">
          <h3 id={title} className="text-xl font-semibold tracking-tight">Compare routes</h3>
          <button type="button" aria-label="Close route comparison" className={secondary} onClick={dismiss}>
            <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden="true">
              <path d="m5 5 10 10M15 5 5 15" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
            </svg>
          </button>
        </div>
        <div className="space-y-3 overflow-y-auto overscroll-contain px-4 pt-1 pb-[max(1rem,env(safe-area-inset-bottom))]">
          {open && report.routeInfo!.map((choice, i) => {
            const count = choice.map!.zones.length
            const current = i === route
            return (
              <button key={i} type="button" aria-current={current} onClick={() => {
                dismiss()
                if (!current) onChoose(i)
              }} className={'block w-full space-y-1.5 rounded-2xl border p-4 text-left text-sm wrap-anywhere active:bg-blue-100 ' +
                (current ? 'border-[#2256dd] bg-blue-50' : 'border-slate-200')}>
                <span className="flex flex-wrap items-center justify-between gap-1 font-semibold">
                  <span className="text-lg">Route {i + 1}</span>{' '}
                  {current && <span className="text-[#2256dd]">Current route</span>}
                </span>{' '}
                <span className="flex flex-wrap justify-between gap-x-3 font-medium tabular-nums">
                  <span>{count} {count === 1 ? 'zone' : 'zones'}</span>{' '}
                  <span>Extra time {addedTime(choice.additionalTimeSeconds)}</span>
                </span>{' '}
                <span className={choice.stretch ? 'block font-semibold text-amber-900' : 'block text-slate-600'}>
                  {choice.stretch ? 'Over time limit' : 'Within time limit'}
                </span>{' '}
                {report.reasons?.[i] && <span className="block">{report.reasons[i]} </span>}
                {choice.zoneDataStale && <span className="block text-amber-950">Zone data is stale. Details may have changed. </span>}
                {report.candidateLimitNotice && <span className="block text-amber-950">{report.candidateLimitNotice} </span>}
                {numberedStops(report.routes[i]!).map(({ stop, label }, index) => stop.notices.length > 0 && (
                  <span key={index} className="block border-t border-slate-200 pt-2 text-amber-950">
                    <strong>{label}</strong>{' '}
                    {stop.notices.map((text, j) => <span key={j} className="block whitespace-pre-line">{text} </span>)}
                  </span>
                ))}
              </button>
            )
          })}
        </div>
      </dialog>
    </>
  )
}

type Session = ReturnType<typeof useZoneReview>

function reviewMessage({ report, route, pending, active, kept, skipped, undidReserve }: Session) {
  if (pending === 'verify') return 'Checking review…'
  if (pending === 'undo') return 'Undoing change…'
  if (pending === 'accept') return 'Checking reserve…'
  if (pending) return 'Checking alternatives…'
  const review = report.review
  if (!review?.revision) return
  if (skipped) return 'Reserve skipped. Zone removed.'
  if (undidReserve) return 'Reserve removed.'
  if (!review.removed) return review.canUndo ? 'Reserve accepted.' : 'Zone restored.'
  if (review.reserve && !report.routeInfo![route]!.zoneDataStale) return
  if (!review.suggested && report.routeInfo![route]!.map!.private_access) return 'Zone removed. No replacement fits.'
  if (!review.suggested) return 'Zone removed. No replacement fits. Zones with uncertain timing are unavailable.'
  const info = report.routeInfo![route]!
  const zones = info.map!.zones
  const name = zones.find(zone => zone.id === review.suggested)!.name
  const accepted = kept.has(review.suggested)
  const status = accepted ? 'Replacement kept' : 'Suggested replacement'
  if (info.map!.private_access) return status + ' · ' + name
  if (active !== undefined && zones[active]!.id === review.suggested) {
    return info.additionalTimeRangeSeconds ? status : status + ' · Route extra time ' + addedTime(info.additionalTimeSeconds)
  }
  return (accepted ? status : 'Suggested zone') + ' · ' + name
}

function ReviewUpdate({ session }: { session: Session }) {
  const { pending, error, canUndo, edit } = session
  const message = error ? undefined : reviewMessage(session)
  const offer = !pending && (session.active === undefined || session.proposal?.privateVisit) && session.proposal
  if (!message && !error && !offer) return null
  const undo = canUndo && <button type="button" disabled={!!pending} onClick={() => edit({ action: 'undo' })}
    className="ml-auto min-h-11 shrink-0 rounded-full px-3 font-semibold text-[#2256dd] active:bg-blue-100 disabled:opacity-50">Undo</button>
  return (
    <div className={'rounded-xl bg-slate-50 pl-3 text-sm wrap-anywhere ' +
      (offer ? 'pr-3' : 'flex items-center justify-between gap-2')}>
      <div className="min-w-0 py-2">
        {error && <p role="alert" className="font-medium text-red-800">{error}</p>}
        {message && <p role="status">{message}</p>}
        {offer && <ReserveChoice proposal={offer} onAccept={() => edit({ action: 'accept', zone: offer.zone.id })}
          onDismiss={session.dismissReserve}>{undo}</ReserveChoice>}
      </div>
      {!offer && undo}
    </div>
  )
}

function revealNotice(panel: HTMLElement, row: HTMLElement, footer: HTMLElement) {
  // The footer is sticky unless the optional offer is open.
  const bounds = panel.getBoundingClientRect()
  const top = bounds.top + 4
  const bottom = Math.min(bounds.bottom, footer.getBoundingClientRect().top) - 4
  const rect = row.getBoundingClientRect()
  if (rect.top < top || rect.height > bottom - top) panel.scrollTop += rect.top - top
  else if (rect.bottom > bottom) panel.scrollTop += rect.bottom - bottom
}

// Sticky navigation can be visible inside details but clipped by the short-screen
// wrapper or the route itself. Adjust those from the inside out without moving
// the selected zone or undoing the reserve panel's own scroll position.
function revealKeyboardFocus(panel: HTMLElement | null) {
  const target = document.activeElement
  if (!(target instanceof HTMLElement) || !panel?.contains(target) || !target.matches(':focus-visible')) return
  const wrapper = panel.closest<HTMLElement>('.zone-details')
  const route = panel.closest<HTMLElement>('.route-review')
  if (wrapper) revealIn(wrapper, target)
  if (route) revealIn(route, target)
}

function revealIn(viewport: HTMLElement, target: HTMLElement) {
  const bounds = viewport.getBoundingClientRect()
  const rect = target.getBoundingClientRect()
  if (!rect.height || rect.height > bounds.height) return
  const margin = Math.min(4, (bounds.height - rect.height) / 2)
  if (rect.top < bounds.top + margin) viewport.scrollTop += rect.top - bounds.top - margin
  else if (rect.bottom > bounds.bottom - margin) viewport.scrollTop += rect.bottom - bounds.bottom + margin
}

function revealPrivatePanel(panel: HTMLElement) {
  panel.scrollTop = 0
  // On very short screens the map and minimum review height exceed the viewport.
  panel.scrollIntoView?.({ block: 'nearest' })
}

function SelectedRoute({ session, geometry, info, editor }: {
  editor?: StopEditor
  session: Session; geometry: RouteGeometry; info: Info
}) {
  const { report, route, active, setActive, editable, edit, pending, error, revision } = session
  const { zones } = geometry
  const remaining = zones.flatMap((zone, index) => session.kept.has(zone.id) ? [] : [index])
  const inspecting = !!geometry.private_access && active !== undefined && !session.proposal && !session.unavailable
  const focused = inspecting && !!remaining.length
  const zoneId = useId()
  const privatePanel = useRef<HTMLDivElement>(null)
  const privateHeading = useRef<HTMLParagraphElement>(null)
  const [awaitingPin, setAwaitingPin] = useState(false)
  const visitList = useRef<HTMLOListElement>(null)
  const details = useRef<HTMLElement>(null)
  const heading = useRef<HTMLHeadingElement>(null)
  const zoneActions = useRef<HTMLDivElement>(null)
  const review = useRef<HTMLButtonElement>(null)
  const notice = useRef<{ first: number; scrollTop: number } | undefined>(undefined)
  const moveFocus = useRef(false)
  const lastRevision = useRef(0)
  const lastSkipped = useRef(false)

  function revealVisit() {
    const row = visitList.current?.querySelector<HTMLElement>('[aria-current="true"]')
    const title = privateHeading.current
    const panel = details.current
    // Start at the selected zone. Nearest-edge scrolling can clip its name.
    if (panel && row && (row.contains(title) || (!title && row.offsetHeight > panel.clientHeight))) {
      panel.scrollTop += row.getBoundingClientRect().top - panel.getBoundingClientRect().top
      return
    }
    row?.scrollIntoView?.({ block: 'nearest' })
    if (!title || !panel) return
    // A sticky heading can cover the start of the selected visit. On short
    // screens the heading scrolls with the list and takes priority instead.
    if (getComputedStyle(title).position !== 'sticky') panel.scrollTop = 0
    else if (row) panel.scrollTop -= Math.max(0, title.getBoundingClientRect().bottom - row.getBoundingClientRect().top)
  }

  function revealZoneActions() {
    const row = zoneActions.current
    const button = document.activeElement
    const panel = details.current
    if (!row || !panel || !(button instanceof HTMLElement) || !row.contains(button)) return
    // Pinned actions can share the panel with the heading. In a narrow
    // column the row scrolls with the notices and carries its own label.
    if (getComputedStyle(row).position === 'sticky') {
      if (button.matches(':focus-visible')) panel.scrollTop = 0
      return
    }
    // Include the zone label unless wrapping leaves room only for the focused action.
    const target = row.offsetHeight <= panel.clientHeight ? row : button
    target.scrollIntoView?.({ block: 'nearest' })
  }

  function showZoneForKeyboard(event: React.FocusEvent<HTMLDivElement>) {
    if (event.target.matches(':focus-visible')) revealZoneActions()
  }

  function openDetails(first?: number) {
    notice.current = first === undefined ? undefined : { first, scrollTop: details.current?.scrollTop ?? 0 }
    moveFocus.current = true
    setActive(first ?? remaining[0] ?? 0)
  }

  function stepTo(index: number) {
    // At either end the activated control disappears or becomes disabled.
    moveFocus.current = index === 0 || index === zones.length - 1
    setActive(index)
  }

  function returnToRoute() {
    moveFocus.current = true
    setActive(undefined)
  }

  useLayoutEffect(() => {
    function onResize() {
      // Rotation can move the selected visit below the fold as earlier stops wrap.
      if (privateHeading.current?.classList.contains('private-inspection')) revealVisit()
      const panel = details.current
      const footer = review.current?.parentElement
      const row = panel?.querySelector<HTMLElement>('[data-notice]:focus')
      if (panel && row && footer) revealNotice(panel, row, footer)
      revealZoneActions()
      revealKeyboardFocus(privatePanel.current ?? panel)
    }
    window.addEventListener('resize', onResize)
    return () => window.removeEventListener('resize', onResize)
  }, [])

  useLayoutEffect(() => {
    const panel = details.current
    if (geometry.private_access) {
      if (privateHeading.current) privateHeading.current.scrollTop = 0
      const changed = revision !== lastRevision.current || (session.skipped && !lastSkipped.current)
      const offer = panel?.querySelector<HTMLElement>('[data-reserve-offer]')
      if (changed) (offer ?? panel)?.focus({ preventScroll: true })
      // During review the update and Undo travel with the selected visit.
      // Otherwise the offer, verification status or error is above the list.
      // Verification removes the kept heading. Only a new pin selection
      // should scroll the confirmed estimate away again.
      const showVisit = privateHeading.current || moveFocus.current
      if (focused || (showVisit && active !== undefined && !pending && !error && !session.proposal)) revealVisit()
      else if (panel && (changed || pending || error || moveFocus.current)) {
        panel.scrollTop = 0
        if (privatePanel.current) revealPrivatePanel(privatePanel.current)
      }
      revealKeyboardFocus(privatePanel.current)
      moveFocus.current = false
      lastRevision.current = revision
      lastSkipped.current = session.skipped
      return
    }
    if (session.skipped && !pending && !error) moveFocus.current = true
    if (revision !== lastRevision.current) {
      lastRevision.current = revision
      notice.current = undefined
      moveFocus.current = true
    }
    if (panel && (active !== undefined || pending || error)) panel.scrollTop = 0
    if (!moveFocus.current) {
      // Previous can retain keyboard focus across a change of zone.
      if (document.activeElement?.matches(':focus-visible')) revealZoneActions()
      revealKeyboardFocus(panel)
      return
    }
    moveFocus.current = false
    if (active !== undefined) {
      heading.current?.focus({ preventScroll: true })
      return
    }
    const saved = notice.current
    notice.current = undefined
    if (!panel) return
    const row = saved && panel.querySelector<HTMLButtonElement>(`[data-notice="${saved.first}"]`)
    panel.scrollTop = row ? saved.scrollTop : 0
    if (row && review.current?.parentElement) revealNotice(panel, row, review.current.parentElement)
    const offer = panel.querySelector<HTMLElement>('[data-reserve-offer]')
    if (!row && offer) panel.scrollTop += offer.getBoundingClientRect().top - panel.getBoundingClientRect().top - 8
    const launcher = row ?? offer ?? review.current ?? heading.current
    launcher?.focus({ preventScroll: true })
  }, [active, awaitingPin, revision, pending, error, session.skipped, session.proposal, focused, geometry.private_access])
  const range = info.additionalTimeRangeSeconds
  const stops = report.routes[route]!
  const numbered = numberedStops(stops)
  const placed = geometry.placed_stop_indices?.length ?? 0
  const selected = active === undefined ? undefined : zones[active]
  function nextOutstanding(index: number) {
    return remaining.find(i => i > index) ??
      (geometry.private_access ? remaining.find(i => i < index) : undefined)
  }

  function keepAndAdvance() {
    if (!selected || active === undefined) return
    session.keep(selected.id)
    const next = nextOutstanding(active)
    if (next === undefined) returnToRoute()
    else {
      // Keep can stay enabled below the reset scroll position on short screens.
      moveFocus.current = true
      setActive(next)
    }
  }
  function stopIndex(index: number) {
    return numbered.findIndex(({ first, count }) => index < first + count)
  }
  const at = active === undefined ? undefined : stopIndex(active)
  // Shared walks overlap. Only the last path covers the full visit.
  const group = at === undefined ? undefined : numbered[at]
  const metres = group && zones[group.first + group.count - 1]?.walk?.outbound_metres
  const visit = at === undefined ? undefined : stops[at]
  // Use only the selected alternative's original checked legs, never the
  // general route or a line connecting the centres of the zones.
  const access = geometry.private_access
  const journey = useMemo(() => {
    const warnings = new Map(access?.warnings.map(({ leg, marked }) => [leg, marked] as const))
    return {
      placed_stop_indices: geometry.placed_stop_indices,
      locations: geometry.locations ?? [geometry.legs[0]!.shape[0]!, geometry.legs.at(-1)!.shape.at(-1)!],
      legs: geometry.legs.map(({ shape }, index) => {
        const marked = warnings.get(index)
        return marked ? { shape, warned: true, marked } : { shape, warned: false }
      }),
      zone_data_stale: !!info.zoneDataStale,
    }
  }, [access, geometry, info])
  const warnings = (
    <>
      {info.stretch && <p className="font-medium text-amber-900">Stretch route exceeds your additional-time limit. {report.reasons?.[route]}</p>}
      {info.zoneDataStale && <p>Zone data is stale. Details may have changed.</p>}
      {report.candidateLimitNotice && <p>{report.candidateLimitNotice}</p>}
    </>
  )
  const estimate = <p className="text-center text-xs text-slate-600">Manoeuvre times are estimates. Allow time to rejoin traffic.</p>
  if (access) {
    const canKeep = selected && !session.kept.has(selected.id)
    const time = range ? <ReserveRange range={range} /> : (
      <p><strong>Extra time · {addedTime(info.additionalTimeSeconds)}</strong> · {info.stretch ? 'Over time limit' : 'Within time limit'}</p>
    )
    const ready = !remaining.length && !session.proposal && !session.unavailable
    const zoneHeading = (confirmed: boolean) => (
      <p ref={privateHeading} id={zoneId} aria-live="polite" aria-atomic="true"
        className={(focused ? 'private-heading' : 'min-w-0 basis-full') +
          (confirmed ? ' private-inspection' : '') + ' text-sm font-semibold wrap-anywhere text-[#006451]'}>
        {inspecting && selected && <>
          Zone {active + 1} of {zones.length} · {selected.name}
          {!confirmed && (canKeep ? ' · Pending' : ' · Kept')}
          {!visit?.reserve && <SelectedZoneFacts facts={selected.facts} />}
          {selected.walk && <span className="block">Walk{selected.walk.outbound_metres !== undefined &&
            ' · ' + walkDistance(selected.walk.outbound_metres) + ' to this zone'}
            <span aria-hidden="true" className="scroll-cue">Scroll ↓</span>
          </span>}
        </>}
      </p>
    )
    const visits = access.visits.map(({ zone, leg, vertex, mark }, index): VerifiedVisit => {
      const { first, count, stop } = numbered[index]!
      return {
        visitId: JSON.stringify([zone, leg, vertex]),
        stop: zones[first]!.stop,
        zones: [zones[first]!, ...zones.slice(first + 1, first + count)],
        privateRoadAssociation: mark === null ? null : JSON.stringify([mark, journey.legs[leg]!.marked![mark]]),
        notices: stop.notices,
        reserve: !!stop.reserve,
      }
    })
    return (
      <>
        <RouteMap journey={journey} zones={zones} visits={numbered} active={active} onZone={index => {
          if (awaitingPin) setAwaitingPin(false)
          if (index === active && !awaitingPin) revealVisit()
          else openDetails(index)
        }} />
        <div ref={privatePanel} className="review-panel private-review mx-auto min-h-0 w-full max-w-xl basis-[50dvh] flex-col"
          onFocus={() => revealKeyboardFocus(privatePanel.current)}
          onFocusCapture={event => {
            // Restore the estimate without scrolling the focused action out of reach.
            if (details.current && event.target.closest('[role=group][aria-describedby], [data-use-route]')) details.current.scrollTop = 0
          }}>
          <RouteConfirmation key={revision} journey={journey} verifiedVisits={visits} activeVisit={at} visitList={visitList}
            details={details} pending={!!pending || !!session.proposal} unavailable={session.unavailable}
            keptHeading={ready && inspecting && !awaitingPin ? zoneHeading : undefined}
            readyTime={ready && <div className="pb-1">{time}</div>}
            zoneReview={remaining.length ? {
              zoneId,
              heading: zoneHeading(false),
              member: focused && group ? active - group.first : undefined,
              onOverview: returnToRoute,
              onReview: () => openDetails(active === undefined ? undefined : nextOutstanding(active)),
              onKeep: canKeep ? keepAndAdvance : undefined,
              reveal: revealVisit,
            } : undefined}
            verify={report.review ? session.verify : undefined}
            onConfirmed={() => {
              // Preserve the map selection, but show the estimate until a fresh pin activation.
              setAwaitingPin(true)
              if (details.current) details.current.scrollTop = 0
            }}
            update={report.review && <ReviewUpdate session={session} />}
            onReject={editable ? zone => edit({ action: 'reject', zone, requestReserve: true }) : undefined}>
            <section aria-label="Route details" className="space-y-1 py-2 text-sm wrap-anywhere">
              {!ready && time}
              {warnings}
              {estimate}
            </section>
          </RouteConfirmation>
        </div>
      </>
    )
  }
  return (
    <>
      <RouteMap journey={journey} zones={zones} visits={numbered} active={active}
        onZone={editor?.editing || pending ? undefined : setActive} {...(pending ? {} : editor?.map)} />
      <div className={editor?.editing ? 'review-panel contents' : 'review-panel zone-details contents'}>
        {editor?.notices}
        {editor?.editing && <div className="mx-auto max-h-[15dvh] w-full max-w-xl overflow-y-auto px-4 text-sm">
          {(editable || revision > 0) && <p className="py-1 font-medium">Confirming a stop replans the route and resets your zone choices.</p>}
          {numbered.map(({ stop, first, label }) => {
            const at = zones[first]!.stop
            // The sheet already carries the notice when this exact point is selected.
            const preview = editor.map.preview
            const previewed = preview && preview.latitude === at.latitude && preview.longitude === at.longitude
            const notices = stop.notices.filter(text => !previewed || text !== stoppingNotice)
            if (!notices.length) return null
            return (
              <p key={first} className="py-1 wrap-anywhere">
                <strong>{label}</strong>{' '}
                {notices.map((text, j) => <span key={j} className="block whitespace-pre-line">{text}</span>)}
              </p>
            )
          })}
        </div>}
        {editor?.sheet ?? <section ref={details} aria-label="Route details" onFocus={() => revealKeyboardFocus(details.current)}
          className={'relative max-h-[39dvh] shrink-0 space-y-2 overflow-y-auto bg-white px-4 pt-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] shadow-[0_-4px_22px_#10233a09]' +
            (range && selected && editable ? '' : ' scroll-pb-16')}>
          <div className="zone-summary flex items-center justify-between gap-3" aria-live="polite">
            {selected && active !== undefined ? (
              <div className="min-w-0">
                <p className="text-sm font-medium text-slate-600">Zone {active + 1} of {zones.length} · Stop {at! + 1} of {stops.length}</p>
                <div className="flex flex-wrap items-baseline gap-x-2">
                  <h3 ref={heading} tabIndex={-1} className="text-xl font-semibold tracking-tight wrap-anywhere">{selected.name}</h3>
                  {editable && <strong className="text-sm text-slate-600">{session.kept.has(selected.id) ? 'Kept' : 'Pending'}</strong>}
                </div>
                {!visit?.reserve && <SelectedZoneFacts facts={selected.facts} />}
              </div>
            ) : (
              <div>
                <h3 ref={heading} tabIndex={revision ? -1 : undefined} className="text-2xl font-semibold tracking-tight">{zones.length ? zones.length + (zones.length === 1 ? ' zone' : ' zones') : editor?.result || revision ? 'No suggested zones' : 'No stops'}</h3>
                <p className="text-sm text-slate-600">{placed ? placed + (placed === 1 ? ' placed stop' : ' placed stops') + ' · ' : stops.length ? stops.length + (stops.length === 1 ? ' stop' : ' stops') + ' · ' : ''}{info.stretch ? 'Over time limit' : range ? 'Timing uncertain' : 'Within time limit'}</p>
              </div>
            )}
            {selected ? <button disabled={!!pending} className={secondary + ' px-4 text-sm'} onClick={returnToRoute}>Overview</button> : range ? null : (
              <div className="shrink-0 text-right">
                <p className="text-lg font-semibold tabular-nums">{addedTime(info.additionalTimeSeconds)}</p>
                <p className="text-sm text-slate-600">Extra time</p>
              </div>
            )}
          </div>
          {editable && zones.length > 0 && (
            <p aria-live="polite" aria-atomic="true" className="text-sm font-medium text-[#006451]">
              <span>{session.kept.size} of {zones.length} kept · {remaining.length} to review</span>
              {!selected && remaining.length > 0 && session.kept.size > 0 && (
                <span className="block text-slate-600">Still to review · {remaining.map(index => index + 1).join(', ')}</span>
              )}
            </p>
          )}
          {range && <ReserveRange range={range} />}
          {visit?.reserve && <ReserveWarning />}
          {report.review && <ReviewUpdate session={session} />}
          <div className="space-y-1.5 text-sm text-slate-700 empty:hidden">
            {selected?.walk && group && (
              <p className="text-balance wrap-anywhere">
                {metres !== undefined && <><strong>{walkDistance(metres)} each way</strong> · </>}
                <span>Walk toward {visit?.additionalZones?.length
                  ? `zones ${group.first + 1}–${group.first + group.count} in order`
                  : `zone ${active! + 1}`}, then return to the car.</span>
              </p>
            )}
            {warnings}
            {visit?.notices.map((text, i) => <p key={i} className="flex items-center gap-2 font-medium wrap-anywhere whitespace-pre-line text-amber-950">
              <svg width="20" height="20" className="shrink-0 text-amber-700" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                <circle cx="12" cy="12" r="9" /><path d="M12 7v6m0 4h.01" />
              </svg>
              {text}
            </p>)}
          </div>
          {active === undefined && zones.length > 0 && (
            <>
              <div className="divide-y divide-slate-100 text-sm empty:hidden">
                {numbered.map(({ stop, first, label }) => {
                  if (!stop.notices.length && !stop.reserve) return null
                  return (
                    <button key={first} data-notice={first} disabled={!!pending} type="button" onClick={() => openDetails(first)}
                      className="flex min-h-11 w-full items-center justify-between gap-2 py-0.5 text-left active:bg-slate-50">
                      <span className="min-w-0">
                        <span className="font-semibold">{label}{stop.reserve && ' · Reserve · ' + zones[first]!.name}</span>
                        {stop.reserve && <ReserveWarning />}
                        {stop.notices.map((text, i) => <span key={i} className="block wrap-anywhere whitespace-pre-line text-slate-700">{text}</span>)}
                      </span>
                      <span aria-hidden="true" className="text-xl text-slate-500">›</span>
                    </button>
                  )
                })}
              </div>
              <div className={session.proposal ? 'py-1' : 'sticky bottom-0 bg-white py-1'}>
                <button ref={review} disabled={!!pending} type="button" className={action + ' w-full'} onClick={() => openDetails()}>Review zones</button>
              </div>
            </>
          )}
          {active !== undefined && selected && editable && (
            // Keep the zone with the actions without overlaying Undo or stopping notices.
            <div onFocus={showZoneForKeyboard} ref={zoneActions} role="group" aria-labelledby={zoneId}
              className={'zone-actions items-stretch gap-2 text-sm ' + (range
                ? 'flex flex-wrap py-1 wrap-anywhere'
                : navigation + ' [@media(min-height:40rem)]:sticky')}>
              <span id={zoneId} className={'w-full font-semibold' + (range ? '' : ' hidden')}>Zone {active + 1} · {selected.name}</span>
              <button type="button" aria-label="Previous" className={secondary + ' disabled:opacity-40'}
                disabled={!!pending || active === 0} onClick={() => stepTo(active - 1)}>
                <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden="true">
                  <path d="m12 4-6 6 6 6" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
                </svg>
              </button>
              <button type="button" className={secondary + ' flex-[1.3] px-2 text-[#2256dd] active:bg-blue-100 disabled:opacity-50'}
                disabled={!!pending} onClick={() => edit({ action: 'reject', zone: selected.id, requestReserve: true })}>Suggest another</button>
              <button type="button" className="min-h-12 flex-1 rounded-full bg-[#2256dd] px-2 font-semibold text-white active:bg-blue-800 disabled:opacity-50"
                disabled={!!pending} onClick={keepAndAdvance}>Keep zone</button>
            </div>
          )}
          {active !== undefined && selected && !editable && (
            <div onFocus={showZoneForKeyboard} ref={zoneActions} role="group" aria-labelledby={zoneId}
              className={navigation + ' zone-actions gap-3'}>
              <span id={zoneId} className="hidden text-sm font-semibold">Zone {active + 1} · {selected.name}</span>
              <button type="button" className={secondary + ' flex-1 disabled:opacity-40'} disabled={active === 0} onClick={() => stepTo(active - 1)}>Previous</button>
              {active + 1 < zones.length ?
                <button type="button" className={action + ' flex-[2]'} onClick={() => stepTo(active + 1)}>Next zone</button> :
                <button type="button" className={action + ' flex-[2]'} onClick={returnToRoute}>Back to route</button>}
            </div>
          )}
          {stops.length > 0 && estimate}
        </section>}
      </div>
    </>
  )
}

type Props = { report: Report; onEdit: () => void; editor?: StopEditor }

export default function RecommendedRoute(props: Props) {
  // A new solve can arrive without a placement revision. Reset all selection
  // and pending work together without putting the session token in a React key.
  const token = props.report.review?.token
  // Read-only private replans can have neither a token nor a revision.
  const privateReport = props.report.routeInfo?.[0]?.map?.private_access ? props.report : undefined
  const [solve, setSolve] = useState({ token, privateReport, index: 0 })
  if (solve.token !== token || solve.privateReport !== privateReport) {
    setSolve({ token, privateReport, index: solve.index + 1 })
  }
  if (privateReport) {
    return <RouteSession key={`private-${solve.index}-${props.report.review?.revision}`} report={props.report} onEdit={props.onEdit} />
  }
  return <RouteSession key={solve.index} {...props} />
}

function RouteSession({ report: initial, onEdit, editor }: Props) {
  const session = useZoneReview(initial, editor)
  const { report, route, pending } = session
  const info = report.routeInfo![route]!
  const hasWalk = info.map!.zones.some(zone => zone.walk)
  return (
    <section aria-label="Route with zones" className={'route-review fixed inset-0 z-50 flex flex-col overflow-y-auto bg-white text-[#112337] ' +
      (info.map!.private_access ? 'private-route' : '')}>
      <header className="flex shrink-0 flex-wrap items-center gap-x-1 gap-y-1 px-2 pt-[calc(env(safe-area-inset-top)+0.375rem)] pb-1.5">
        <button type="button" autoFocus aria-label={editor?.editing ? 'Cancel placement' : 'Back to edit'} className={secondary} onClick={editor?.editing ? editor.cancel : onEdit}>
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d="M20 12H4m7-7-7 7 7 7" />
          </svg>
        </button>
        <h2 className={info.map!.zones.length ? 'sr-only' : 'mr-auto text-lg font-semibold tracking-tight'}>Your route</h2>
        {info.map!.zones.length > 0 && (
          <div className={'flex min-w-0 flex-wrap items-center justify-evenly gap-1 text-[12px] font-medium min-[430px]:text-sm ' +
            (info.map!.private_access ? 'flex-1' : hasWalk || report.routes.length > 1 ? 'order-last w-full pb-1' : 'order-last w-full pb-1 min-[370px]:order-none min-[370px]:w-auto min-[370px]:flex-1 min-[370px]:pb-0')} aria-label="Map key" role="group">
            <span className="flex items-center gap-1.5">
              <svg width="26" height="14" viewBox="0 0 26 14" fill="none" aria-hidden="true">
                <path d="M3 7H23" stroke="#2256dd" strokeWidth="6" strokeLinecap="round" />
                <path d="m11 3 5 4-5 4" stroke="white" strokeWidth="2" />
              </svg>
              Drive
            </span>
            <span className="flex items-center gap-1.5">
              <span className="size-3 rounded-full border-[3px] border-[#112337]" />Car stop
            </span>
            {hasWalk && (
              <span className="flex items-center gap-1">
                <svg width="26" height="14" aria-hidden="true">
                  <line x1="2" y1="7" x2="24" y2="7" stroke="#006451" strokeWidth="3" strokeDasharray="6 9" strokeLinecap="round" />
                </svg>
                Walk
              </span>
            )}
            <span className="flex items-center gap-1.5">
              <span aria-hidden="true" className="grid size-5 min-h-[1.25em] min-w-[1.25em] place-items-center leading-none rounded-full bg-[#007664] text-xs font-bold text-white">1</span>
              Zone
            </span>
          </div>
        )}
        {report.routes.length > 1 && (
          <RouteChooser report={report} route={route} disabled={editor?.editing || !!pending} onChoose={session.choose} />
        )}
        {pending && editor ? <fieldset disabled className="ml-auto opacity-50">{editor.start}</fieldset> : editor?.start}
      </header>
      <SelectedRoute key={route} session={session} geometry={info.map!} info={info} editor={editor} />
    </section>
  )
}
