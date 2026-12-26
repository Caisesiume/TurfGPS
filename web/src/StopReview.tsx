import { useId, useRef, useState } from 'react'

type StopNotice = { zone: number; additionalZones?: number[]; notices: string[] }
type RouteInfo = { stretch: boolean; gain?: number[]; zoneDataStale?: boolean; additionalTimeSeconds?: string }
type Report = { routes: StopNotice[][]; routeInfo?: RouteInfo[]; candidateLimitNotice: string }

function validSeconds(value: unknown) {
  if (typeof value !== 'string' || value === '-0') return false
  const match = /^(-?)(0|[1-9]\d{0,9})(?:\.(\d{0,8}[1-9]))?$/.exec(value)
  if (!match) return false
  // The grammar bounds the conversion. Reject any wrap in Go's signed time.Duration.
  const [, sign, whole, fraction = ''] = match
  const nanos = BigInt(`${sign}${whole}${fraction.padEnd(9, '0')}`)
  return BigInt.asIntN(64, nanos) === nanos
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

function explanations(report: Report) {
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
    const zones = new Intl.ListFormat('en').format(gain.map(String))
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

export function parse(text: string, source: 'file' | 'service' = 'file') {
  const report: Partial<Report> | null = JSON.parse(text)
  if (!Array.isArray(report?.routes) || typeof report.candidateLimitNotice !== 'string' ||
    (report.candidateLimitNotice !== '' && (!report.candidateLimitNotice.trim() || /\p{Number}/u.test(report.candidateLimitNotice))) ||
    !report.routes.every(route => Array.isArray(route) && route.every(validVisit)) ||
    (report.routeInfo !== undefined && (!Array.isArray(report.routeInfo) ||
      report.routeInfo.length !== report.routes.length ||
      !report.routeInfo.every(info => typeof info?.stretch === 'boolean' &&
        (info.additionalTimeSeconds === undefined || validSeconds(info.additionalTimeSeconds)) &&
        (typeof info.zoneDataStale === 'boolean' || (source === 'file' && info.zoneDataStale === undefined))))) ||
    (source === 'service' && !report.routeInfo)) {
    throw new Error('Unsupported report')
  }
  const data = report as Report
  return { ...data, source, reasons: explanations(data) }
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
