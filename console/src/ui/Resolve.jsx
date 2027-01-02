import { useState } from 'react'
import { useSession } from '../session.jsx'
import { useAction } from './hooks.js'
import { Button, Failure, Field } from './parts.jsx'

// Resolve asks what was done and records it. onDecide gets the status, the note and whether to
// settle the others too. start is a note already written, and others says what the box settles.
export function Resolve({ onDecide, onCancel, start = '', others = '', ticked = false }) {
  const { user } = useSession()
  const [text, setText] = useState(start)
  const [also, setAlso] = useState(ticked)
  const [missing, setMissing] = useState(false)
  const resolve = useAction((status) => onDecide(status, text.trim(), Boolean(others) && also))
  const decide = (status) => {
    setMissing(!text.trim())
    if (text.trim()) resolve.run(status)
  }
  return (
    <form className="form" onSubmit={(e) => { e.preventDefault(); decide('resolved') }}>
      <Field label="O que foi feito?" hint={`${start ? 'A causa já está escrita. Complete com o que você fez. ' : ''}Fica registrado com o nome de ${user.name || user.email} e não pode ser editado.`} error={missing && 'Escreva o que foi feito. Só marcar como resolvido não conta a história.'}>
        <textarea autoFocus rows={2} maxLength={2000} value={text} onChange={(e) => { setText(e.target.value); setMissing(false) }} />
      </Field>
      {others && (
        <label className="check">
          <input type="checkbox" checked={also} onChange={(e) => setAlso(e.target.checked)} />
          {others}
        </label>
      )}
      <Failure error={resolve.error} />
      <div className="actions">
        <Button type="submit" kind="solid" busy={resolve.busy} busyLabel="Registrando…">Marcar como resolvido</Button>
        <Button disabled={resolve.busy} onClick={() => decide('ignored')}>Dispensar</Button>
        <Button kind="quiet" onClick={onCancel}>Cancelar</Button>
      </div>
      <p className="note">Dispensar é para o que não pede ação, como uma diferença já conhecida.</p>
    </form>
  )
}

export function Decision({ status, resolution, by, at }) {
  return (
    <p className="finding-decision">
      {resolution}
      <span>{status === 'ignored' ? 'Dispensado' : 'Resolvido'} por {by} em {at}</span>
    </p>
  )
}
