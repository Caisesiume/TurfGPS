import LiveJourney from './LiveJourney'
import StopReview from './StopReview'
import SampleJourney from './SampleJourney'
import { LOCAL_SERVICE } from './apiBaseUrl'
import { useEffect, useRef, useState } from 'react'
import { apiBaseUrl, fetchServiceGreeting } from './api'

type ServiceStatus =
  | { state: 'checking' }
  | { state: 'reachable'; greeting: string }
  | { state: 'unreachable'; reason: string }

// What the service details say in each state. A browser reports a refused cross-origin
// answer and a dead network the same way, so the unreachable state names no
// cause; the error itself is shown beneath it as detail, not as the message.
function describe(status: ServiceStatus): string {
  switch (status.state) {
    case 'checking':
      return 'Checking the service…'
    case 'reachable':
      return status.greeting
    case 'unreachable':
      return 'The service could not be reached.'
  }
}

function Tool({ title, icon, children }: { title: string; icon: string; children: React.ReactNode }) {
  return (
    <details name="tools" className="group/tool">
      <summary className="flex min-h-12 cursor-pointer list-none items-center gap-3 text-sm font-semibold [&::-webkit-details-marker]:hidden">
        <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 text-[#2256dd]" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
          <path d={icon} />
        </svg>
        {title}
        <svg aria-hidden="true" viewBox="0 0 20 20" className="ml-auto size-5 group-open/tool:rotate-180" fill="none" stroke="currentColor" strokeWidth="1.6">
          <path d="m5 8 5 5 5-5" />
        </svg>
      </summary>
      <div className="pb-4 [&>section]:rounded-none [&>section]:border-0 [&>section]:p-0 [&>section]:shadow-none [&_button]:min-h-11 [&_button]:rounded-full [&_.bg-teal-800]:rounded-full [&_.bg-teal-800]:bg-[#2256dd]">
        {children}
      </div>
    </details>
  )
}

export default function App() {
  const menuToggle = useRef<HTMLElement>(null)
  const [status, setStatus] = useState<ServiceStatus>({ state: 'checking' })

  useEffect(() => {
    const controller = new AbortController()

    fetchServiceGreeting(controller.signal)
      .then((greeting) => setStatus({ state: 'reachable', greeting }))
      .catch((error: unknown) => {
        if (controller.signal.aborted) return
        setStatus({
          state: 'unreachable',
          reason: error instanceof Error ? error.message : String(error),
        })
      })

    return () => controller.abort()
  }, [])

  return (
    <main className="min-h-dvh bg-[#f5f7f9] pt-[env(safe-area-inset-top)] pr-[max(1rem,env(safe-area-inset-right))] pb-[calc(1.5rem+env(safe-area-inset-bottom))] pl-[max(1rem,env(safe-area-inset-left))] text-[#112337]">
      <div className="mx-auto max-w-lg has-[.fixed.inset-0.z-50]:[&>header]:hidden">
        <header className="relative py-3">
          <h1 className="flex min-h-11 items-center gap-2 text-[1.375rem] font-bold tracking-tight">
            <svg aria-hidden="true" viewBox="0 0 36 36" className="size-9" fill="none" stroke="#2256dd" strokeWidth="3.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M7 28h16a5 5 0 0 0 0-10H13a5 5 0 0 1 0-10h16m-4-4 4 4-4 4" />
              <circle cx="7" cy="28" r="4.5" fill="#a0eccb" strokeWidth="3" />
            </svg>
            TurfGPS
          </h1>
          <details className="group/menu" onKeyDown={event => {
            if (event.key !== 'Escape') return
            event.currentTarget.open = false
            menuToggle.current?.focus()
          }}>
            <summary ref={menuToggle} className="absolute top-3 right-0 flex min-h-11 cursor-pointer list-none items-center gap-2 rounded-full bg-white px-4 text-sm font-semibold hover:bg-blue-50 active:bg-blue-100 [&::-webkit-details-marker]:hidden">
              <svg aria-hidden="true" viewBox="0 0 20 20" className="size-5" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
                <path className="group-open/menu:hidden" d="M3 7h14M3 13h14" />
                <path className="hidden group-open/menu:block" d="m5 5 10 10M5 15 15 5" />
              </svg>
              Menu
            </summary>
            <div className="mt-3 divide-y divide-slate-100 rounded-2xl bg-white px-4 py-1">
              <Tool title="Import report" icon="M12 16V3m-5 5 5-5 5 5M4 14v4q0 3 3 3h10q3 0 3-3v-4">
                <StopReview />
              </Tool>
              {import.meta.env.DEV && apiBaseUrl === LOCAL_SERVICE && (
                <Tool title="Try a sample" icon="M6 4l12 8-12 8Z">
                  <SampleJourney />
                </Tool>
              )}
              <Tool title="Service details" icon="M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 11v5m0-9v.5">
                <p role="status" className="text-sm wrap-anywhere">{describe(status)}</p>
                {status.state === 'unreachable' && (
                  <p className="mt-1 text-sm wrap-anywhere text-slate-600">{status.reason}</p>
                )}
                <p className="mt-2 break-all font-mono text-xs text-slate-600">{apiBaseUrl}</p>
              </Tool>
            </div>
          </details>
        </header>
        <LiveJourney />
      </div>
    </main>
  )
}
