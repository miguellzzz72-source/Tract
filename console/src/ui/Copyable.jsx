import { useState } from 'react'
import { useAction } from './hooks.js'
import { Button, Failure } from './parts.jsx'

// Copyable is a value to paste somewhere else.
export function Copyable({ label, value }) {
  const [copied, setCopied] = useState(false)
  const copy = useAction(async () => {
    await navigator.clipboard.writeText(value)
    setCopied(true)
  })
  return (
    <div className="copyable">
      <span className="row-sub">{label}</span>
      <code>{value}</code>
      <Button kind="quiet" onClick={copy.run} aria-label={`Copiar ${label.toLowerCase()}`}>{copied ? 'Copiado' : 'Copiar'}</Button>
      <Failure error={copy.error} />
    </div>
  )
}
