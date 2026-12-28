import { useId, useRef } from 'react'
import { attributes } from './attributes'

export type AttributeOrderEditorProps = {
  requiredForStops?: boolean
  value: readonly number[] | undefined
  onChange: (order: number[] | undefined) => void
}

export default function AttributeOrderEditor({ value, onChange, requiredForStops }: AttributeOrderEditorProps) {
  const hint = useId()
  const dragged = useRef<number | null>(null)

  function move(id: number, rank: number) {
    if (!value || value[rank - 1] === id || !value.includes(id)) return
    const next = value.filter(item => item !== id)
    next.splice(rank - 1, 0, id)
    onChange(next)
  }

  return (
    <fieldset className="min-w-0 text-sm">
      <legend className="sr-only">Attribute preferences</legend>
      <label className="flex min-h-12 cursor-pointer items-center gap-3 font-semibold">
        <input type="checkbox" aria-required={requiredForStops} aria-describedby={hint} className="size-5 accent-[#2256dd]" checked={value !== undefined}
          onChange={event => onChange(event.target.checked ? [...attributes.keys()] : undefined)} />
        Use my attribute order
      </label>
      <p id={hint} className="ml-8 text-slate-600">
        {requiredForStops && <strong className="font-semibold text-[#112337]">Required for stops. </strong>}
        Choose which zone types matter most to you.
      </p>
      {value && <details open className="group">
        <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between font-semibold text-[#2256dd]">
          Review ranking
          <svg aria-hidden="true" className="size-5 group-open:rotate-180" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
            <path d="m6 9 6 6 6-6" />
          </svg>
        </summary>
        <p className="mb-2 text-slate-600">Rarest first to start. Drag or select a rank. Rank 1 is highest.</p>
        <ol className="divide-y divide-slate-200">
          {value.map((id, index) => (
            <li key={id} className="flex items-center justify-between gap-2 py-1"
              onDragOver={event => event.preventDefault()}
              onDrop={event => {
                event.preventDefault()
                if (dragged.current !== null) move(dragged.current, index + 1)
                dragged.current = null
              }}>
              <span draggable className="flex min-w-0 flex-1 cursor-grab items-center gap-2 py-2 wrap-anywhere"
                onDragStart={event => {
                  dragged.current = id
                  event.dataTransfer?.setData('text/plain', String(id))
                }}
                onDragEnd={() => { dragged.current = null }}>
                <svg aria-hidden="true" className="size-5 shrink-0 text-slate-500" viewBox="0 0 24 24" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                  <path d="M5 9h14M5 15h14" />
                </svg>
                {attributes.get(id)}
              </span>
              <select aria-label={`Rank for ${attributes.get(id)}`} value={index + 1}
                className="min-h-11 min-w-16 rounded-full bg-[#f5f7f9] px-3 text-base font-semibold focus:outline-2 focus:outline-[#2256dd]"
                onChange={event => move(id, Number(event.target.value))}>
                {value.map((_, i) => <option key={i} value={i + 1}>{i + 1}</option>)}
              </select>
            </li>
          ))}
        </ol>
      </details>}
    </fieldset>
  )
}
