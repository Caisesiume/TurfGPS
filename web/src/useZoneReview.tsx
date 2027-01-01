import { useLayoutEffect, useRef, useState } from 'react'
import type { parse } from './StopReview'
import type { StopEditor } from './useStopEditor'
import { editReview, ReviewUnavailableError, verifyPrivateReview, type ReviewAction } from './zoneReview'

type Report = ReturnType<typeof parse>
type Snapshot = { report: Report; route: number }

// LiveJourney remounts this session only on a successful new solve. Opening
// or cancelling placement leaves both the proposal and its undo point intact.
export default function useZoneReview(initial: Report, editor?: StopEditor) {
  const [route, setRoute] = useState(0)
  const [updated, setUpdated] = useState<Report>()
  const [previous, setPrevious] = useState<Snapshot>()
  const [undidReserve, setUndidReserve] = useState(false)
  const [skipped, setSkipped] = useState(false)
  const [active, setActive] = useState<number>()
  const [kept, setKept] = useState<Set<number>>(() => new Set())
  const [pending, setPending] = useState<ReviewAction['action'] | 'verify'>()
  const [error, setError] = useState<Error>()
  const request = useRef<AbortController | null>(null)
  const rejected = useRef(new Set<number>())
  useLayoutEffect(() => () => request.current?.abort(), [])

  const report = updated ?? initial
  const review = report.review
  const unavailable = error instanceof ReviewUnavailableError
  const editable = !unavailable && !!review?.routes[route]

  const info = report.routeInfo?.[route]
  const privateRoute = !!info?.map?.private_access
  const reserve = review?.reserve
  const visit = reserve?.privateVisit
  const boundVisit = visit && visit.zone === reserve?.zone.id && (visit.mark === null || Number.isInteger(visit.mark))
  const proposal = editable && !info?.zoneDataStale && (!privateRoute || (!skipped && boundVisit))
    ? reserve : undefined

  function dismissReserve() {
    if (!review || request.current) return
    setSkipped(true)
    setError(undefined)
    // Private verification and Undo require the original checked report.
    if (!privateRoute) setUpdated({ ...report, review: { ...review, reserve: undefined } })
  }

  function choose(index: number) {
    if (index !== route) setKept(new Set())
    setRoute(index)
    setActive(undefined)
    if (!unavailable) setError(undefined)
  }

  function keep(id: number) {
    // Keeping a private recommendation is local, even on a read-only solve.
    if (request.current || editor?.editing || unavailable) return
    if (privateRoute ? proposal || active === undefined || info?.map?.zones[active]?.id !== id : !editable) return
    setKept(current => new Set(current).add(id))
  }

  async function verify() {
    if (!review || !privateRoute || proposal || unavailable || request.current) return false
    const controller = new AbortController()
    request.current = controller
    setPending('verify')
    setError(undefined)
    try {
      await verifyPrivateReview(report, controller.signal)
      return !controller.signal.aborted
    } catch (reason) {
      if (!controller.signal.aborted) {
        setError(reason instanceof ReviewUnavailableError ? reason :
          new ReviewUnavailableError('Could not verify this review. Replan your journey.'))
      }
      return false
    } finally {
      if (!controller.signal.aborted) {
        request.current = null
        setPending(undefined)
      }
    }
  }

  async function edit(action: ReviewAction) {
    if (!review || unavailable || request.current || editor?.editing) return
    if (privateRoute && action.action === 'accept' && proposal?.zone.id !== action.zone) return
    const controller = new AbortController()
    request.current = controller
    setPending(action.action)
    setError(undefined)
    try {
      const next = action.action === 'undo'
        ? await editReview(report, route, action, controller.signal, previous)
        : await editReview(report, route, action, controller.signal)
      if (controller.signal.aborted) return
      // Revisions order replies, but an otherwise valid suggestion can still
      // reintroduce a zone removed several edits ago.
      if (action.action === 'reject') {
        const { suggested, reserve } = next.review!
        if (rejected.current.has(suggested) || (reserve && rejected.current.has(reserve.zone.id))) {
          throw new ReviewUnavailableError('This review has changed. Replan your journey.')
        }
        rejected.current.add(action.zone)
      } else if (action.action === 'undo' && review.removed) {
        rejected.current.delete(review.removed)
      }
      const focus = action.action === 'accept' ? action.zone :
        action.action === 'undo' ? review.removed : next.review!.suggested
      const index = next.routeInfo![0]!.map!.zones.findIndex(zone => zone.id === focus)
      editor?.rememberReview?.(next)
      // Even Undo returns a newly checked revision. A matching zone ID
      // alone says nothing about the approach or the stop on that route.
      setKept(new Set())
      setPrevious(action.action === 'undo' ? undefined : { report, route })
      setUndidReserve(action.action === 'undo' && !review.removed)
      setSkipped(false)
      setUpdated(next)
      setRoute(0)
      setActive(index < 0 ? undefined : index)
    } catch (reason) {
      if (!controller.signal.aborted) {
        if (reason instanceof ReviewUnavailableError) {
          setKept(new Set())
          setPrevious(undefined)
          if (report.routeInfo?.[route]?.additionalTimeRangeSeconds) {
            // Do not synthesize a route by stripping unpriced stops from a stale edit.
            setError(new ReviewUnavailableError(reason.message + ' Showing the original plan.'))
            setUpdated(undefined)
            setRoute(0)
            setActive(undefined)
            return
          } else if (!privateRoute && review.reserve) {
            setUpdated({ ...report, review: { ...review, reserve: undefined } })
          }
        }
        setError(reason instanceof Error ? reason : new Error('Replan your journey to review zones again.'))
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null
        setPending(undefined)
      }
    }
  }

  return { report, route, proposal, skipped, undidReserve, dismissReserve, choose, active, setActive, editable, edit, verify, kept, keep, pending, error: error?.message,
    unavailable, canUndo: !unavailable && !!previous && review?.canUndo, revision: review?.revision ?? 0 }
}
