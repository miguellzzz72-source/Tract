import { useState } from 'react'
import { recon } from '../api.js'
import { contractMessage, emptyLine, toContract, toForm } from '../fees.js'
import { useSession } from '../session.jsx'
import { useAction } from './hooks.js'
import { Button, Failure, Field, Notice, Section } from './parts.jsx'

const number = { inputMode: 'decimal' }

export function FeeForm({ source, onSave }) {
  const { canWrite } = useSession()
  const saved = source.config.fee_contract
  const [form, setForm] = useState(() => toForm(saved))
  const [done, setDone] = useState(false)
  const change = (next) => { setForm(next); setDone(false) }
  const setLine = (index, key) => (e) =>
    change({ ...form, lines: form.lines.map((line, i) => (i === index ? { ...line, [key]: e.target.value } : line)) })
  const save = useAction(async (contract) => {
    await recon.setFees(source.source_id, contract)
    setDone(true)
    onSave?.()
    return true
  })
  if (!canWrite) return null

  const refused = contractMessage(save.error?.detail)
  return (
    <Section split title="Taxas contratadas" note="O que foi combinado com este provedor. Cada conciliação desta fonte é conferida com estas taxas.">
      <details className="options" open={Boolean(saved) || undefined}>
        <summary>{saved ? 'Ver e editar' : 'Cadastrar taxas'}</summary>
        <form className="form" onSubmit={(e) => { e.preventDefault(); save.run(toContract(form)) }}>
          {form.lines.map((line, i) => (
            <fieldset key={i} className="fee-line">
              <legend>{line.nome || `Meio de pagamento ${i + 1}`}</legend>
              <div className="fee-grid">
                <Field label="Meio de pagamento">
                  <input required value={line.nome} onChange={setLine(i, 'nome')} placeholder="Cartão de crédito" />
                </Field>
                <Field label="Como aparece no extrato" hint="Palavras separadas por vírgula.">
                  <input value={line.reconhecer} onChange={setLine(i, 'reconhecer')} placeholder="cartao, credito" />
                </Field>
                <Field label="Taxa em %">
                  <input {...number} required value={line.percentual} onChange={setLine(i, 'percentual')} placeholder="2,99" />
                </Field>
                <Field label="Valor fixo por venda">
                  <input {...number} value={line.fixo} onChange={setLine(i, 'fixo')} placeholder="0,49" />
                </Field>
                <Field label="Taxa mínima">
                  <input {...number} value={line.minimo} onChange={setLine(i, 'minimo')} />
                </Field>
                <Field label="Prazo de repasse, em dias">
                  <input inputMode="numeric" pattern="\d{1,4}" value={line.prazo_dias} onChange={setLine(i, 'prazo_dias')} />
                </Field>
                <Field label="Contagem do prazo">
                  <select value={line.dias} onChange={setLine(i, 'dias')}>
                    <option value="corridos">Dias corridos</option>
                    <option value="uteis">Dias úteis</option>
                  </select>
                </Field>
                <Field label="Parcelas, de">
                  <input inputMode="numeric" pattern="\d{1,2}" value={line.parcelas_de} onChange={setLine(i, 'parcelas_de')} />
                </Field>
                <Field label="Parcelas, até">
                  <input inputMode="numeric" pattern="\d{1,2}" value={line.parcelas_ate} onChange={setLine(i, 'parcelas_ate')} />
                </Field>
                <Field label="Vale a partir de">
                  <input type="date" value={line.vigencia_inicio} onChange={setLine(i, 'vigencia_inicio')} />
                </Field>
                <Field label="Vale até">
                  <input type="date" value={line.vigencia_fim} onChange={setLine(i, 'vigencia_fim')} />
                </Field>
              </div>
              {form.lines.length > 1 && (
                <Button kind="quiet" onClick={() => change({ ...form, lines: form.lines.filter((_, n) => n !== i) })}>Remover esta linha</Button>
              )}
            </fieldset>
          ))}
          <Button onClick={() => change({ ...form, lines: [...form.lines, emptyLine()] })}>Adicionar meio de pagamento</Button>
          <Field label="Como as linhas de taxa aparecem no extrato" hint="Palavras separadas por vírgula.">
            <input required value={form.feeTerms} onChange={(e) => change({ ...form, feeTerms: e.target.value })} />
          </Field>
          <Field label="Feriados" hint="Datas como 2027-01-01, separadas por vírgula. Contam no prazo de repasse.">
            <input value={form.holidays} onChange={(e) => change({ ...form, holidays: e.target.value })} />
          </Field>
          {refused ? <Notice tone="error"><p>{refused}</p></Notice> : <Failure error={save.error} />}
          {done && <Notice title="Taxas salvas"><p>As conciliações desta fonte já são conferidas com elas.</p></Notice>}
          <Button type="submit" kind="solid" busy={save.busy} busyLabel="Salvando…">Salvar taxas</Button>
        </form>
      </details>
    </Section>
  )
}
