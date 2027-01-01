import { useState } from 'react'
import { FileField, useFile } from './FileField.jsx'
import { Button } from './parts.jsx'

// FileForm asks for one file. onSend gets it and how it writes amounts, and answers whether
// it worked.
export function FileForm({ label, hint, submit, busyLabel, kind = 'solid', savedFormat = '', busy, onSend, accept, children }) {
  const value = useFile(savedFormat)
  const [checked, setChecked] = useState(false)

  async function send(e) {
    e.preventDefault()
    setChecked(true)
    if (value.file && !value.problem && await onSend(value.file, value.amountFormat)) {
      value.pick(null)
      setChecked(false)
    }
  }

  return (
    <form className="form" onSubmit={send}>
      <FileField label={label} hint={hint} value={value} checked={checked} accept={accept} />
      {children}
      <Button type="submit" kind={kind} busy={busy} busyLabel={busyLabel}>{submit}</Button>
    </form>
  )
}
