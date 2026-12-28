export default function PrivateAccessAlert() {
  return (
    <div role="alert" className="mt-3 flex items-start gap-3 rounded-2xl bg-amber-50 p-4 text-sm leading-5 text-amber-950">
      <svg aria-hidden="true" viewBox="0 0 24 24" className="size-6 shrink-0" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
        <path d="M10.3 4a2 2 0 0 1 3.4 0l8 14a2 2 0 0 1-1.7 3H4a2 2 0 0 1-1.7-3Z M12 9v4m0 4h.01" />
      </svg>
      <div>
        <p className="mb-1 text-base leading-6 font-semibold">This route includes private property. Please reconsider this route.</p>
        <p>One possible route needs private access review.</p>
        <p>No stops can be shown.</p>
      </div>
    </div>
  )
}
