import { useId, useRef, useState } from 'react'
import { journeyRequest, type Input, type Point } from './journey'
import { validatePrivateAccess, validateReserveVisit, type PrivateAccess, type PrivateVisit } from './privateVisits'

export type MapZone = Point & {
  id: number
  name: string
  stop: Point
  facts?: { takeoverPoints: number; pointsPerHour: number; typeId?: number; additionalTimeSeconds?: string }
  walk?: { outbound: Point[]; return: Point[]; outbound_metres?: number; return_metres?: number }
}
export type RouteGeometry = {
  legs: { shape: Point[] }[]
  zones: MapZone[]
  private_access?: PrivateAccess
  locations?: Point[]
  placed_stop_indices?: number[]
}

type StopNotice = { zone: number; additionalZones?: number[]; notices: string[]; reserve?: SelectedReserve }
type RouteInfo = {
  stretch: boolean
  gain?: number[]
  zoneDataStale?: boolean
  additionalTimeSeconds?: string
  additionalTimeRangeSeconds?: { lower: string; upper: string }
  map?: RouteGeometry
}
type SelectedReserve = {
  coordinateBorderline: true
  stoppingUnverified: true
  upperBoundSeconds: string
}
export type ReserveProposal = SelectedReserve & { zone: MapZone; privateVisit?: PrivateVisit; requiresWalk?: boolean }
export type Review = {
  token: string
  revision: number
  routes: boolean[]
  removed: number
  suggested: number
  canUndo: boolean
  reserve?: ReserveProposal
}
export type Report = { routes: StopNotice[][]; routeInfo?: RouteInfo[]; candidateLimitNotice: string; review?: Review }

function durationNanos(value: unknown) {
  if (typeof value !== 'string' || value === '-0') return
  const match = /^(-?)(0|[1-9]\d{0,9})(?:\.(\d{0,8}[1-9]))?$/.exec(value)
  if (!match) return
  // The grammar bounds the conversion. Reject any wrap in Go's signed time.Duration.
  const [, sign, whole, fraction = ''] = match
  const nanos = BigInt(`${sign}${whole}${fraction.padEnd(9, '0')}`)
  if (BigInt.asIntN(64, nanos) === nanos) return nanos
}

function JourneyTime({ seconds }: { seconds?: string }) {
  if (seconds === undefined) return null
  const [integer, decimal] = seconds.replace(/^-/, '').split('.')
  const whole = BigInt(integer!)
  const minutes = whole / 60n
  const fraction = decimal ? `.${decimal}` : ''
  const duration = (seconds.startsWith('-') ? '−' : '') +
    (minutes ? `${minutes} min ` : '') + `${whole % 60n}${fraction} s`
  return <span className="block text-sm text-balance wrap-anywhere">Additional time for the whole journey: {duration}</span>
}

function explanations(report: Report, source: 'file' | 'service') {
  const captures = report.routes.map(route =>
    new Set(route.flatMap(stop => [stop.zone, ...stop.additionalZones ?? []])))
  const within = captures.filter((_, i) => report.routeInfo?.[i]?.stretch === false)
  const union = new Set(within.flatMap(ids => [...ids]))
  return report.routeInfo?.map(({ stretch, gain }, i) => {
    if (gain === undefined) return
    const visits = captures[i]
    if (!stretch || !visits || !within.length || !Array.isArray(gain) || !gain.length) throw new Error('Invalid gain')
    const claimed = new Set(gain)
    const ordered = [...visits].filter(id => claimed.has(id))
    if (gain.length !== ordered.length || gain.some((id, j) => id !== ordered[j])) throw new Error('Invalid gain')
    const mapped = source === 'service' ? report.routeInfo?.[i]?.map : undefined
    const names = mapped && new Map(mapped.zones.map(z => [z.id, z.name]))
    const zones = new Intl.ListFormat('en').format(gain.map(id => names?.get(id) ?? String(id)))
    if (gain.every(id => !union.has(id))) {
      return `The extra time adds ${gain.length === 1 ? 'zone' : 'zones'} ${zones}.`
    }
    if (!gain.every(id => union.has(id)) || within.some(ids => gain.every(id => ids.has(id)))) {
      throw new Error('Invalid combination')
    }
    return `The extra time lets you capture zones ${zones} together.`
  })
}

function validVisit(value: unknown): value is StopNotice {
  if (!value || typeof value !== 'object') return false
  const visit = value as Partial<StopNotice>
  if (visit.additionalZones !== undefined && !Array.isArray(visit.additionalZones)) return false
  const zones = [visit.zone, ...visit.additionalZones ?? []]
  return zones.every(id => Number.isSafeInteger(id) && (id ?? 0) > 0) &&
    new Set(zones).size === zones.length &&
    Array.isArray(visit.notices) &&
    visit.notices.every((text: unknown) => typeof text === 'string' && text.trim() !== '')
}

function exactFields(value: unknown, ...keys: string[]): value is Record<string, unknown> {
  return !!value && typeof value === 'object' && !Array.isArray(value) &&
    Object.keys(value).length === keys.length && keys.every(key => Object.hasOwn(value, key))
}

function coordinates(value: Record<string, unknown>): value is Record<string, unknown> & Point {
  const { latitude, longitude } = value
  return typeof latitude === 'number' && Math.abs(latitude) <= 90 &&
    typeof longitude === 'number' && Math.abs(longitude) <= 180
}

function validPoint(value: unknown): value is Point {
  return exactFields(value, 'latitude', 'longitude') && coordinates(value)
}

function samePoint(a: Point, b: Point) {
  return a.latitude === b.latitude && a.longitude === b.longitude
}

function validWalk(value: unknown, stop: Point, target: Point): value is NonNullable<MapZone['walk']> {
  if (!exactFields(value, 'outbound', 'return')) {
    if (!exactFields(value, 'outbound', 'return', 'outbound_metres', 'return_metres')) return false
    const metres = value.outbound_metres
    if (typeof metres !== 'number' || !Number.isFinite(metres) || metres <= 0 || metres !== value.return_metres) return false
  }
  const { outbound, return: back } = value
  if (!Array.isArray(outbound) || !Array.isArray(back) || outbound.length < 2 ||
    outbound.length !== back.length || !outbound.every(validPoint) || !back.every(validPoint)) return false
  return samePoint(outbound[0]!, stop) && samePoint(outbound.at(-1)!, target) &&
    outbound.every((p, i) => samePoint(p, back[back.length - 1 - i]!) &&
      (!i || !samePoint(p, outbound[i - 1]!)))
}

function validFacts(value: unknown) {
  if (!value || typeof value !== 'object') return false
  const typed = Object.hasOwn(value, 'typeId')
  const timed = Object.hasOwn(value, 'additionalTimeSeconds')
  if (!exactFields(value, 'takeoverPoints', 'pointsPerHour', ...(typed ? ['typeId'] : []),
    ...(timed ? ['additionalTimeSeconds'] : []))) return false
  const int16 = (n: unknown, min: number) => typeof n === 'number' && Number.isInteger(n) && n >= min && n <= 32767
  return int16(value.takeoverPoints, 0) && int16(value.pointsPerHour, 0) &&
    (!typed || int16(value.typeId, 1)) && (!timed || (durationNanos(value.additionalTimeSeconds) ?? -1n) >= 0n)
}

function validZone(zone: unknown, allowFacts = false): zone is MapZone {
  const hasWalk = !!zone && Object.hasOwn(zone, 'walk')
  const hasFacts = allowFacts && !!zone && Object.hasOwn(zone, 'facts')
  return exactFields(zone, 'id', 'name', 'latitude', 'longitude', 'stop',
    ...(hasWalk ? ['walk'] : []), ...(hasFacts ? ['facts'] : [])) &&
    (!hasFacts || validFacts(zone.facts)) &&
    typeof zone.name === 'string' && !!zone.name.trim() && typeof zone.id === 'number' &&
    Number.isSafeInteger(zone.id) && zone.id > 0 && coordinates(zone) && validPoint(zone.stop) &&
    (!hasWalk || validWalk(zone.walk, zone.stop, zone))
}

function reserveBound(value: unknown, proposal: boolean, privateProposal = false) {
  if (!exactFields(value, 'coordinateBorderline', 'stoppingUnverified', 'upperBoundSeconds',
    ...(proposal ? ['zone'] : []), ...(privateProposal ? ['privateVisit', 'requiresWalk'] : []))) return
  if (value.coordinateBorderline !== true || value.stoppingUnverified !== true ||
    (proposal && (!validZone(value.zone) || value.zone.walk?.outbound_metres !== undefined || value.zone.id > 2147483647))) return
  const nanos = durationNanos(value.upperBoundSeconds)
  if (nanos !== undefined && nanos > 0n) return nanos
}

type PlacementEcho = Pick<ReturnType<typeof journeyRequest>, 'locations' | 'indices'>

function validMap(value: unknown, visits: StopNotice[], placed?: PlacementEcho, privateMode: PrivateMode = false, allowEmpty = false) {
  if (!exactFields(value, 'legs', 'zones', ...(privateMode ? ['private_access'] : []), ...(placed ? ['locations', 'placed_stop_indices'] : []))) return false
  const { legs, zones } = value
  if (!Array.isArray(zones) || !Array.isArray(legs) || !legs.length) return false
  if (placed) {
    const { locations, placed_stop_indices: indices } = value
    if (legs.length !== placed.locations.length - 1 ||
      !Array.isArray(locations) || locations.length !== placed.locations.length ||
      !locations.every((p, i) => validPoint(p) && p.latitude === placed.locations[i]!.latitude &&
        p.longitude === placed.locations[i]!.longitude) ||
      !Array.isArray(indices) || indices.length !== placed.indices.length ||
      !indices.every((n, i) => n === placed.indices[i])) return false
  }
  if (!legs.every((leg: unknown) => exactFields(leg, 'shape') && Array.isArray(leg.shape) &&
    leg.shape.length >= 2 && leg.shape.every(validPoint))) return false

  // Routed endpoints may snap. All zones of one walk must share the actual stop.
  let index = 0
  for (const visit of visits) {
    let stop: Point | undefined
    let previous: Point[] | undefined
    let previousMetres = 0
    for (const id of [visit.zone, ...visit.additionalZones ?? []]) {
      const zone: unknown = zones[index++]
      if (!validZone(zone, !visit.reserve) || zone.id !== id) return false
      // Editable shared visits require the checked distance for every prefix.
      if (privateMode === 'review' && visit.additionalZones && zone.walk?.outbound_metres === undefined) return false
      if (stop && !!zone.walk !== (previous !== undefined)) return false
      if (zone.walk) {
        const { outbound, outbound_metres: metres } = zone.walk
        if (metres !== undefined) {
          if (visit.reserve || metres <= previousMetres) return false
          previousMetres = metres
        }
        if (previous && (previous.length >= outbound.length ||
          !previous.every((p, i) => samePoint(p, outbound[i]!)))) return false
        previous = outbound
      }
      if (stop && !samePoint(stop, zone.stop)) return false
      stop = zone.stop
    }
  }
  if (index !== zones.length) return false
  if (privateMode) validatePrivateAccess(value.private_access, legs, zones, visits, allowEmpty)
  return true
}

// Count members outside JSON strings so escaped duplicate keys cannot hide a
// conflicting echo. Unlike journey data, notices and zone names may contain colons.
function decodeServiceReport(text: string, placed: boolean, requestedReserve: boolean) {
  let factsCount = 0
  let members = 0
  let invalidInteger = false
  let privateCount = 0
  let bindingCount = 0
  const report = JSON.parse(text, function (this: unknown, key, value: unknown, context?: { source?: string }) {
    if (key === 'facts') factsCount++
    if (key === 'private_access') privateCount++
    if (key === 'privateVisit') bindingCount++
    if (!requestedReserve && (key === 'reserve' || key === 'additionalTimeRangeSeconds')) throw new Error('Unsolicited reserve')
    if (value && typeof value === 'object' && !Array.isArray(value)) members += Object.keys(value).length
    if (typeof value === 'number' && (Array.isArray(this) || ['revision', 'removed', 'suggested', 'id', 'zone', 'leg', 'mark', 'vertex', 'from', 'to',
      'takeoverPoints', 'pointsPerHour', 'typeId'].includes(key)) &&
      !/^\d+$/.test(context?.source ?? '')) {
      invalidInteger = true
    }
    return value
  })
  if (members !== text.replace(/"(?:[^"\\]|\\.)*"/g, '').split(':').length - 1) throw new Error('Duplicate field')
  if (invalidInteger && (factsCount || placed || privateCount || report?.review !== undefined)) throw new Error('Invalid report integer')
  if (factsCount) {
    // Notice-only and legacy report envelopes tolerate extra fields. Facts must belong to mapped zones.
    for (const info of report.routeInfo ?? []) {
      for (const zone of info?.map?.zones ?? []) if (zone && Object.hasOwn(zone, 'facts')) factsCount--
    }
    if (factsCount) throw new Error('Misplaced zone facts')
  }
  if (bindingCount && (bindingCount !== 1 || !privateCount || !report?.review?.reserve?.privateVisit)) {
    throw new Error('Misplaced private visit')
  }
  if (privateCount && (privateCount !== 1 || report?.routeInfo?.[0]?.map?.private_access === undefined)) {
    throw new Error('Misplaced private access')
  }
  return report
}

type PrivateMode = boolean | 'review'
type EditMode = 'legacy' | 'reserve' | 'accept' | 'private'

// Private edits must start from the exact service report that passed validation.
const privateReports = new WeakMap<Report, string>()
export function checkedPrivateReview(report: Report) {
  const validated = privateReports.get(report)
  if (validated === undefined && !report.routeInfo?.some(info => info.map?.private_access)) return false
  if (validated !== JSON.stringify(report)) throw new Error('Unverified private review')
  return true
}

function validEditRoute(info: RouteInfo, visits: StopNotice[], mode: EditMode, suggested: number) {
  // Rejection comparisons omit the replacement. It must own a separate visit.
  if (info.map?.private_access && suggested && !visits.some(v => v.zone === suggested && !v.additionalZones)) return false
  let bound = 0n
  for (const visit of visits) {
    if (visit.reserve === undefined) {
      if (!exactFields(visit, 'zone', 'notices', ...(visit.additionalZones ? ['additionalZones'] : []))) return false
    } else {
      const nanos = reserveBound(visit.reserve, false)
      if (!nanos || !visit.notices.length || visit.zone === suggested ||
        !exactFields(visit, 'zone', 'notices', 'reserve')) return false
      bound += nanos
    }
  }
  if (!bound) return mode !== 'accept' && exactFields(info, 'stretch', 'zoneDataStale', 'additionalTimeSeconds', 'map')
  const range = info.additionalTimeRangeSeconds
  if (!exactFields(info, 'stretch', 'zoneDataStale', 'additionalTimeRangeSeconds', 'map') ||
    !exactFields(range, 'lower', 'upper')) return false
  const lower = durationNanos(range.lower)
  return lower !== undefined && lower >= 0n && lower + bound === durationNanos(range.upper)
}

function validReview(report: Report, edit?: EditMode) {
  const review = report.review
  const offered = edit === 'reserve' && !!review && Object.hasOwn(review, 'reserve')
  if (!exactFields(review, 'token', 'revision', 'routes', 'removed', 'suggested', 'canUndo',
    ...(offered ? ['reserve'] : []))) return false
  const { token, revision, routes, removed, suggested, canUndo, reserve } = review
  // The final base64url digit of a 32-byte token has two zero padding bits.
  if (typeof token !== 'string' || !/^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(token) ||
    !Number.isSafeInteger(revision) || !Array.isArray(routes) || !routes.length ||
    routes.length !== report.routes.length || !routes.every(flag => typeof flag === 'boolean') ||
    ![removed, suggested].every(id => Number.isInteger(id) && id >= 0 && id <= 2147483647) ||
    canUndo !== (removed > 0 || edit === 'accept') || (!removed && suggested !== 0) ||
    (edit === 'accept' && removed !== 0)) return false
  if (edit ? revision <= 0 || routes.length !== 1 || !routes[0] : revision !== 0 || canUndo) return false
  const access = report.routeInfo?.[0]?.map?.private_access
  if (offered && (!canUndo || suggested !== 0 || !reserve ||
    !reserveBound(reserve, true, !!access) || reserve.zone.id === removed)) return false
  if (edit && !exactFields(report, 'routes', 'routeInfo', 'candidateLimitNotice', 'review')) return false
  return report.routeInfo?.every((info, i) => {
    if (!info.map) return false
    if (edit ? !validEditRoute(info, report.routes[i]!, edit, suggested) : info.additionalTimeSeconds === undefined) return false
    if (access && edit) {
      const selected = report.routes[i]!.filter(stop => stop.reserve)
      const count = selected.length + Number(offered)
      if (count > 1 || (count && info.zoneDataStale)) return false
      if (reserve) {
        if (reserve.requiresWalk !== !!reserve.zone.walk) return false
        validateReserveVisit(access, info.map.legs, reserve.zone, reserve.privateVisit)
      }
    }
    const ids = new Set(info.map.zones.map(zone => zone.id))
    return ids.size === info.map.zones.length && info.map.zones.every(zone => zone.id <= 2147483647) &&
      !ids.has(removed) && (!suggested || ids.has(suggested)) && (!reserve || !ids.has(reserve.zone.id))
  })
}

export function parse(text: string, source: 'file' | 'service' = 'file', input?: Input, privateVisits: PrivateMode = false) {
  const request = source === 'service' && input && input.placements !== undefined
    ? journeyRequest(input) : undefined
  const report = readReport(text, source, request?.indices.length ? request : undefined, undefined, privateVisits)
  if (privateVisits && input && report.routeInfo?.[0]?.map?.legs.length !== (input.intermediates?.length ?? 0) + 1) {
    throw new Error('Wrong private route leg count')
  }
  return report
}

export function parseReviewEdit(text: string, previous: RouteGeometry, mode: EditMode | 'private-reserve' | 'private-accept' = 'legacy') {
  const placed = previous.locations && { locations: previous.locations, indices: previous.placed_stop_indices! }
  const isPrivate = mode === 'private' || mode === 'private-reserve' || mode === 'private-accept'
  if (!!previous.private_access !== isPrivate) throw new Error('Private review mismatch')
  const edit = mode === 'private-reserve' ? 'reserve' : mode === 'private-accept' ? 'accept' : mode
  return readReport(text, 'service', placed, edit, isPrivate && 'review')
}

function readReport(text: string, source: 'file' | 'service', placed?: PlacementEcho, edit?: EditMode, privateVisits: PrivateMode = false) {
  const report: Partial<Report> | null = source === 'service'
    ? decodeServiceReport(text, !!placed, edit === 'reserve' || edit === 'accept') : JSON.parse(text)
  if (!Array.isArray(report?.routes) || typeof report.candidateLimitNotice !== 'string' ||
    (report.candidateLimitNotice !== '' && (!report.candidateLimitNotice.trim() || /\p{Number}/u.test(report.candidateLimitNotice))) ||
    !report.routes.every(route => Array.isArray(route) && route.every(visit =>
      validVisit(visit) && (edit || visit.reserve === undefined))) ||
    (report.routeInfo !== undefined && (!Array.isArray(report.routeInfo) ||
      report.routeInfo.length !== report.routes.length ||
      !report.routeInfo.every(info => typeof info?.stretch === 'boolean' &&
        (info.additionalTimeRangeSeconds !== undefined ? !!edit :
          (!placed && info.additionalTimeSeconds === undefined) || durationNanos(info.additionalTimeSeconds) !== undefined) &&
        (typeof info.zoneDataStale === 'boolean' || (source === 'file' && info.zoneDataStale === undefined))))) ||
    (source === 'service' && !report.routeInfo)) {
    throw new Error('Unsupported report')
  }
  const data = report as Report
  if (privateVisits && !data.routeInfo?.[0]?.map?.private_access) throw new Error('Missing private access')
  if (source === 'file') {
    delete data.review
    for (const { map } of data.routeInfo ?? []) {
      if (map?.private_access !== undefined) throw new Error('Private access in file')
      if (Array.isArray(map?.zones)) for (const zone of map.zones) {
        delete zone?.walk
        delete zone?.facts
      }
    }
  }
  if (placed && !data.routeInfo?.length) throw new Error('Missing route map')
  if (source === 'service' && data.routeInfo && (placed || data.routeInfo.some(info => info.map !== undefined))) {
    const info = data.routeInfo[0]
    const hasPrivate = info?.map?.private_access !== undefined
    const editable = privateVisits === 'review'
    // Undo of an acceptance can restore the empty route after the last rejection.
    const allowEmpty = editable && !!edit && !data.review?.suggested && (!!data.review?.removed || edit === 'reserve')
    if (hasPrivate && ((!editable && privateVisits !== true) || placed || data.routes.length !== 1 ||
      (editable && data.review?.routes?.[0] !== true) ||
      !exactFields(data, 'routes', 'routeInfo', 'candidateLimitNotice', ...(editable ? ['review'] : [])) ||
      (!edit && !exactFields(info, 'stretch', 'zoneDataStale', 'additionalTimeSeconds', 'map')) ||
      !data.routes[0]!.every(stop => exactFields(stop, 'zone', 'notices', ...(stop.additionalZones?.length ? ['additionalZones'] : []),
        ...(edit && stop.reserve ? ['reserve'] : []))))) {
      throw new Error('Unsupported private report')
    }
    if (!data.routeInfo.every((info, i) => validMap(info.map, data.routes[i]!, placed, privateVisits, allowEmpty))) {
      throw new Error('Invalid route map')
    }
  }
  if ((edit || data.review !== undefined) && !validReview(data, edit)) throw new Error('Invalid review')
  const result = { ...data, source, reasons: explanations(data, source) }
  if (privateVisits === 'review') privateReports.set(result, JSON.stringify(result))
  return result
}

export function Visits({ report }: { report: ReturnType<typeof parse> }) {
  const routeGroup = useId()
  const compareRoutes = report.source === 'service' && report.routes.length > 1
  const [route, setRoute] = useState(0)
  const [index, setIndex] = useState(0)
  const visits = report.routes[route] ?? []
  const current = visits[index]
  const button = 'rounded-lg border border-slate-300 px-3 py-2 text-sm font-medium disabled:opacity-40'
  return (
    <div className="mt-4 space-y-3">
      {report.candidateLimitNotice && (
        <p role="status" className="rounded-md bg-teal-50 p-3 text-sm wrap-anywhere whitespace-pre-line text-teal-950">
          {report.candidateLimitNotice}
        </p>
      )}
      {compareRoutes && (
        <fieldset>
          <legend className="mb-2 text-sm font-medium">Choose a route</legend>
          <div className="grid grid-cols-1 gap-2">
            {report.routes.map((stops, i) => {
              const zones = new Set(stops.flatMap(s => [s.zone, ...s.additionalZones ?? []])).size
              return (
                <label key={i} className="cursor-pointer rounded-lg border border-slate-300 p-3 text-sm has-checked:border-teal-700 has-checked:bg-teal-50">
                  <span className="flex flex-wrap items-center gap-x-2 font-semibold">
                    <input type="radio" name={routeGroup} className="accent-teal-800" checked={route === i} onChange={() => {
                      setRoute(i)
                      setIndex(0)
                    }} />
                    Route {i + 1}{' '}
                    <span className="ml-auto font-normal">{zones ? `${zones} ${zones === 1 ? 'zone' : 'zones'}` : 'No stops'}</span>
                  </span>{' '}
                  <span className={report.routeInfo?.[i]?.stretch ? 'font-medium text-amber-900' : 'text-slate-600'}>
                    {report.routeInfo?.[i]?.stretch ? 'Stretch route' : 'Within limit'}
                  </span>{' '}
                  <JourneyTime seconds={report.routeInfo?.[i]?.additionalTimeSeconds} />
                </label>
              )
            })}
          </div>
        </fieldset>
      )}
      {!compareRoutes && report.routes.length > 1 && (
        <label className="flex items-center justify-between text-sm">
          Route
          <select aria-label="Route" className="rounded border p-2" value={route} onChange={event => {
            setIndex(0)
            setRoute(Number(event.target.value))
          }}>
            {report.routes.map((_, i) => (
              <option key={i} value={i}>{i + 1}{report.routeInfo?.[i]?.stretch && ' — Stretch route'}</option>
            ))}
          </select>
        </label>
      )}
      <div aria-live="polite" aria-atomic="true" className="space-y-2">
        {!compareRoutes && <JourneyTime seconds={report.routeInfo?.[route]?.additionalTimeSeconds} />}
        {report.routeInfo?.[route]?.zoneDataStale && (
          <p className="rounded-md bg-amber-50 p-3 text-sm text-amber-950">Zone data is stale. Details may have changed.</p>
        )}
        {!report.routeInfo && report.routes.length > 0 && (
          <p className="text-sm text-slate-600">Time-limit status unavailable in this report.</p>
        )}
        {report.routeInfo?.[route]?.stretch && (
          <p className="rounded-md bg-amber-50 p-3 text-sm font-medium text-amber-950">
            Stretch route exceeds your additional-time limit.
          </p>
        )}
        {report.reasons?.[route] && <p className="text-sm">{report.reasons[route]}</p>}
        {current ? <>
          <h3 className="font-semibold wrap-anywhere">
            {current.additionalZones?.length
              ? `Zones ${[current.zone, ...current.additionalZones].join(', ')}`
              : `Zone ${current.zone}`}
          </h3>
          <p className="text-sm text-slate-600">Stop {index + 1} of {visits.length}</p>
          {current.notices.map((text, i) => (
            <p key={i} className="rounded-md bg-amber-50 p-3 text-sm wrap-anywhere whitespace-pre-line text-amber-950">{text}</p>
          ))}
        </> : <p>{report.routes.length ? 'No stops to review.' : 'No routes were offered.'}</p>}
      </div>
      {visits.length > 1 && (
        <div className="flex justify-between">
          <button className={button} disabled={!index} onClick={() => setIndex(index - 1)}>Previous stop</button>
          <button className={button} disabled={index >= visits.length - 1} onClick={() => setIndex(index + 1)}>Next stop</button>
        </div>
      )}
    </div>
  )
}

export default function StopReview() {
  const [report, setReport] = useState<{ data: ReturnType<typeof parse>; id: number }>()
  const [failed, setFailed] = useState(false)
  const revision = useRef(0)

  function open(file: File) {
    const id = ++revision.current
    setReport(undefined)
    setFailed(false)
    const reader = new FileReader()
    reader.onloadend = () => {
      if (id !== revision.current) return
      try {
        if (typeof reader.result !== 'string') throw new Error('Unreadable file')
        setReport({ data: parse(reader.result), id })
      } catch {
        setFailed(true)
      }
    }
    reader.readAsText(file)
  }

  return (
    <section aria-labelledby="review-heading" className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
      <h2 id="review-heading" className="text-lg font-semibold">Stop notices</h2>
      <p className="mt-1 text-sm text-slate-600">Review a local TurfGPS report. It stays on this device and contains no driving directions.</p>
      <label className="relative mt-3 block cursor-pointer rounded-lg bg-teal-800 px-3 py-2.5 text-center font-medium text-white focus-within:ring-2 focus-within:ring-teal-600 focus-within:ring-offset-2">
        Open stop notices
        <input type="file" accept=".json,application/json" className="absolute inset-0 w-full cursor-pointer opacity-0" onChange={event => {
          const file = event.target.files?.[0]
          event.target.value = ''
          if (file) open(file)
        }} />
      </label>
      {failed && <p role="alert" className="mt-3 text-sm text-red-800">Could not read this report. Choose a valid TurfGPS stop notice file.</p>}
      {report && <Visits key={report.id} report={report.data} />}
    </section>
  )
}
