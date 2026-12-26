import { useRef } from 'react'
import { attributes } from './attributes'

export type AttributeOrderEditorProps = {
  value: readonly number[] | undefined
  onChange: (order: number[] | undefined) => void
}

export default function AttributeOrderEditor({ value, onChange }: AttributeOrderEditorProps) {
  const dragged = useRef<number | null>(null)

  function move(id: number, rank: number) {
    if (!value || value[rank - 1] === id || !value.includes(id)) return
    const next = value.filter(item => item !== id)
    next.splice(rank - 1, 0, id)
    onChange(next)
  }

  return (
    <fieldset className="mb-4 text-sm">
      <legend className="sr-only">Attribute preferences</legend>
      <label className="flex cursor-pointer items-center gap-2 py-2 font-medium">
        <input type="checkbox" className="size-5 accent-teal-800" checked={value !== undefined}
          onChange={event => onChange(event.target.checked ? [...attributes.keys()] : undefined)} />
        Use my attribute order
      </label>
      {value && <>
        <p className="mb-2 text-slate-600">Start with the rarest first. Drag an attribute or choose its rank. Rank 1 is your highest priority. Other ranks shift automatically.</p>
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
                <span aria-hidden="true" className="text-slate-500">⠿</span>
                {attributes.get(id)}
              </span>
              <select aria-label={`Rank for ${attributes.get(id)}`} value={index + 1}
                className="rounded-lg border border-slate-400 px-2 py-2 font-medium focus:outline-2 focus:outline-teal-700"
                onChange={event => move(id, Number(event.target.value))}>
                {value.map((_, i) => <option key={i} value={i + 1}>{i + 1}</option>)}
              </select>
            </li>
          ))}
        </ol>
      </>}
    </fieldset>
  )
}
