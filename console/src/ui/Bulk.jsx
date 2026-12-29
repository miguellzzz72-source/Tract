import { useEffect, useRef, useState } from 'react'
import { recon } from '../api.js'
import { number, plural } from '../format.js'
import { MAX_SELECTED, collectOpen, question } from '../selection.js'
import { useSession } from '../session.jsx'
import { useAction } from './hooks.js'
import { Ask, Button, Failure, Field } from './parts.jsx'

// Bulk decides many findings with one note. It sends exactly the ones that were selected
// and hands the server's answer to onDone, which has to show it.
export function Bulk({ runId, kind, selected, onSelect, onDone, available }) {
  const { user } = useSession()
  const [text, setText] = useState('')
  const [missing, setMissing] = useState(false)
  const [asking, setAsking] = useState('')
  const [capped, setCapped] = useState(false)
  const count = selected.size

  const here = useRef(false)
  useEffect(() => {
    here.current = true
    return () => {
      here.current = false
    }
  }, [])

  const all = useAction(async () => {
    const { ids, more } = await collectOpen((offset, limit) => recon.findings(runId, { status: 'open', kind, limit, offset }))
    // The filter changed meanwhile, and these are not on screen any more.
    if (!here.current) return
    setCapped(more)
    onSelect(ids)
  })
  const decide = useAction(async () => {
    const answer = await recon.resolveMany(runId, [...selected], asking, text.trim())
    clear()
    setText('')
    onDone(answer)
  })

  function clear() {
    setAsking('')
    setCapped(false)
    onSelect(new Set())
  }
  const ask = (status) => {
    setMissing(!text.trim())
    if (text.trim()) setAsking(status)
  }

  return (
    <div className="bulk">
      {(available || count > 0) && (
        <div className="actions">
          <p role="status">{count === 0 ? 'Marque os achados para decidir vários de uma vez.' : plural(count, 'achado selecionado', 'achados selecionados')}</p>
          <Button busy={all.busy} busyLabel="Selecionando…" disabled={decide.busy} onClick={all.run}>{kind ? 'Selecionar todos deste tipo' : 'Selecionar todos'}</Button>
          {count > 0 && <Button kind="quiet" disabled={decide.busy} onClick={clear}>Limpar seleção</Button>}
        </div>
      )}
      <Failure error={all.error} />
      {capped && <p className="note">São mais de {number(MAX_SELECTED)}, o limite de cada vez. Depois de decidir estes, selecione os próximos.</p>}
      {count > MAX_SELECTED && <p className="field-error">O limite é de {number(MAX_SELECTED)} por vez. Desmarque alguns.</p>}
      {count > 0 && (
        <form className="form" onSubmit={(e) => { e.preventDefault(); ask('resolved') }}>
          <Field
            label={count === 1 ? 'O que foi feito com este achado?' : `O que foi feito com estes ${number(count)} achados?`}
            hint={`A mesma observação fica em cada um, com o nome de ${user.name || user.email}, e não pode ser editada.`}
            error={missing && 'Escreva o que foi feito. Só marcar como resolvido não conta a história.'}
          >
            <textarea rows={2} maxLength={2000} value={text} disabled={decide.busy} onChange={(e) => { setText(e.target.value); setMissing(false); setAsking('') }} />
          </Field>
          <Failure error={decide.error} />
          {asking ? (
            <Ask question={question(asking, count)} confirmLabel={asking === 'ignored' ? 'Dispensar' : 'Confirmar'} busy={decide.busy} onCancel={() => setAsking('')} onConfirm={decide.run} />
          ) : (
            <div className="actions">
              <Button type="submit" kind="solid" disabled={count > MAX_SELECTED}>Marcar como resolvidos</Button>
              <Button disabled={count > MAX_SELECTED} onClick={() => ask('ignored')}>Dispensar</Button>
            </div>
          )}
        </form>
      )}
    </div>
  )
}
