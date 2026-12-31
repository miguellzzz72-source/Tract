import { useState } from 'react'
import { billing } from '../api.js'
import { cents, day, plural } from '../format.js'
import { useAction } from '../ui/hooks.js'
import { Button, Failure, Field, FilePick, Notice } from '../ui/parts.jsx'

const why = {
  certain: 'O identificador da cobrança está na linha',
  likely: 'O valor e o nome batem',
  possible: 'Só o valor bate. Confira antes de marcar',
}

const refusals = {
  line_used: 'este depósito já confirmou outra cobrança',
  not_open: 'ela não está mais em aberto',
}

// Statement reads the operator's bank statement and suggests what to confirm.
export function Statement({ onChange }) {
  const [file, setFile] = useState(null)
  const [result, setResult] = useState(null)
  const [picked, setPicked] = useState({})
  const [outcome, setOutcome] = useState(null)
  const read = useAction(async () => {
    const found = await billing.readStatement(file)
    setOutcome(null)
    setResult(found)
    setPicked(Object.fromEntries(found.suggestions.map((s) => [s.receipt.charge_id, ['certain', 'likely'].includes(s.confidence)])))
  })
  const payable = result?.suggestions.filter((s) => s.confidence !== 'wrong_amount') || []
  const chosen = payable.filter((s) => picked[s.receipt.charge_id])
  const confirm = useAction(async () => {
    const done = await billing.confirmPayments(chosen.map((s) => ({ charge_id: s.receipt.charge_id, line: s.line.id })))
    setOutcome({ ...done, names: Object.fromEntries(chosen.map((s) => [s.receipt.charge_id, s.receipt.recurrence.payer.name])) })
    setResult(null)
    setFile(null)
    onChange()
  })
  const other = result?.suggestions.filter((s) => s.confidence === 'wrong_amount') || []

  return (
    <div className="statement">
      <form className="form" onSubmit={(e) => { e.preventDefault(); read.run() }}>
        <Field label="Extrato do seu banco" hint="OFX, CSV ou Excel. O Tract lê, sugere e não guarda o arquivo.">
          <FilePick key={file ? 'chosen' : 'empty'} file={file} onPick={setFile} accept=".ofx,.csv,.xlsx,.xls,.json,.txt" />
        </Field>
        <Failure error={read.error} />
        <Button type="submit" disabled={!file} busy={read.busy} busyLabel="Lendo…">Procurar pagamentos</Button>
      </form>

      {outcome && (
        <Notice title={plural(outcome.confirmed.length, 'pagamento confirmado', 'pagamentos confirmados')} tone={outcome.refused.length ? 'error' : 'plain'}>
          {outcome.refused.map((r) => <p key={r.charge_id}>A cobrança de {outcome.names[r.charge_id]} ficou como estava: {refusals[r.reason] || 'não foi possível confirmar agora'}.</p>)}
        </Notice>
      )}

      {result && (
        <>
          <p className="note">
            {result.deposits > 0 ? `${plural(result.deposits, 'depósito lido', 'depósitos lidos')}, ${result.from === result.to ? `em ${day(result.from)}` : `de ${day(result.from)} a ${day(result.to)}`}.` : 'Nenhum depósito neste arquivo.'}
            {result.unread > 0 && ` ${plural(result.unread, 'linha não pôde ser lida', 'linhas não puderam ser lidas')}.`}
          </p>
          {payable.length === 0 && result.deposits > 0 && <p>Nenhum depósito corresponde a uma cobrança em aberto.</p>}
          {payable.length > 0 && (
            <form onSubmit={(e) => { e.preventDefault(); confirm.run() }}>
              <ul className="rows">
                {payable.map(({ line, receipt, confidence }) => (
                  <li key={receipt.charge_id}>
                    <label className="pick">
                      <input type="checkbox" checked={Boolean(picked[receipt.charge_id])} onChange={(e) => setPicked({ ...picked, [receipt.charge_id]: e.target.checked })} />
                      <span>
                        <span className="row-title">{cents(receipt.recurrence.amount_cents)} de {receipt.recurrence.payer.name}</span>
                        <span className="row-sub">{why[confidence]}</span>
                        <span className="row-sub">No banco, em {day(line.day)}: {line.text || 'sem descrição'}</span>
                      </span>
                    </label>
                  </li>
                ))}
              </ul>
              <Failure error={confirm.error} />
              <Button type="submit" kind="solid" disabled={chosen.length === 0} busy={confirm.busy} busyLabel="Confirmando…">
                {chosen.length === 0 ? 'Marque o que confirmar' : `Confirmar ${plural(chosen.length, 'pagamento', 'pagamentos')}, ${cents(chosen.reduce((sum, s) => sum + s.receipt.recurrence.amount_cents, 0))}`}
              </Button>
            </form>
          )}
          {other.map(({ line, receipt }) => (
            <Notice key={receipt.charge_id} tone="error" title={`${receipt.recurrence.payer.name} pagou outro valor`}>
              <p>A cobrança é de {cents(receipt.recurrence.amount_cents)}, e em {day(line.day)} entraram {cents(line.amount_cents)}. Fale com o cliente antes de confirmar na lista abaixo.</p>
            </Notice>
          ))}
          {result.unsure.length > 0 && (
            <Notice title="Confira estas na lista abaixo">
              <p>O valor aparece no extrato, mas não dá para saber de quem é: {result.unsure.map((r) => r.recurrence.payer.name).join(', ')}.</p>
            </Notice>
          )}
        </>
      )}
    </div>
  )
}
