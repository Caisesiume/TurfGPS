import { useLayoutEffect, useRef, useState } from 'react'
import type { parse } from './StopReview'
import type { StopEditor } from './useStopEditor'
import { editReview, ReviewUnavailableError, type ReviewAction } from './zoneReview'

type Report = ReturnType<typeof parse>
type Snapshot = { report: Report; route: number }

// LiveJourney remounts this session only on a successful new solve. Opening
// or cancelling placement leaves both the proposal and its undo point intact.
export default function useZoneReview(initial: Report, editor?: StopEditor) {
  const [route, setRoute] = useState(0)
  const [updated, setUpdated] = useState<Report>()
  const [previous, setPrevious] = useState<Snapshot>()
  const [active, setActive] = useState<number>()
  const [pending, setPending] = useState<ReviewAction['action']>()
  const [error, setError] = useState<Error>()
  const request = useRef<AbortController | null>(null)
  useLayoutEffect(() => () => request.current?.abort(), [])

  const report = updated ?? initial
  const review = report.review
  const unavailable = error instanceof ReviewUnavailableError
  const editable = !unavailable && !!review?.routes[route]

  function choose(index: number) {
    setRoute(index)
    setActive(undefined)
    if (!unavailable) setError(undefined)
  }

  async function edit(action: ReviewAction) {
    if (!review || unavailable || request.current || editor?.editing) return
    const controller = new AbortController()
    request.current = controller
    setPending(action.action)
    setError(undefined)
    try {
      const next = action.action === 'undo'
        ? await editReview(report, route, action, controller.signal, previous)
        : await editReview(report, route, action, controller.signal)
      if (controller.signal.aborted) return
      const focus = action.action === 'undo' ? review.removed : next.review!.suggested
      const index = next.routeInfo![0]!.map!.zones.findIndex(zone => zone.id === focus)
      editor?.rememberReview?.(next)
      setPrevious(action.action === 'undo' ? undefined : { report, route })
      setUpdated(next)
      setRoute(0)
      setActive(index < 0 ? undefined : index)
    } catch (reason) {
      if (!controller.signal.aborted) {
        setError(reason instanceof Error ? reason : new Error('Replan your journey to review zones again.'))
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null
        setPending(undefined)
      }
    }
  }

  return { report, route, choose, active, setActive, editable, edit, pending, error: error?.message,
    canUndo: !unavailable && !!previous && review?.canUndo, revision: review?.revision ?? 0 }
}
