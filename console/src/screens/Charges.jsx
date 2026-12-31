import { useState } from 'react'
import { billing } from '../api.js'
import { cents, day, lastDay, localDate } from '../format.js'
import { useSession } from '../session.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { Button, Confirm, Empty, Failure, Field, Loaded, Notice, QR, Section } from '../ui/parts.jsx'
import { Statement } from './Statement.jsx'

function standing({ status, claimed_at: claimed, due }) {
  if (status === 'paid') return 'Paga'
  if (status === 'returned') return 'Devolvida'
  if (claimed) return 'Aguardando confirmação'
  return Date.now() > new Date(due).getTime() + 27 * 3600 * 1000 ? 'Vencida' : 'Em aberto'
}

// Charges are the Pix charges of the plan, for who pays them.
export function Charges({ billed, plans, canPay, onChange }) {
  const cancel = useAction(async () => {
    await billing.cancel()
    onChange()
  })
  const { recurrence, invoices, error } = billed
  if (error) return <Section title="Cobranças"><Failure error={error} onRetry={onChange} /></Section>
  if (!recurrence) return null
  const plan = plans.find((p) => p.id === recurrence.plan_id)?.name || recurrence.plan_id
  const open = invoices.find((i) => i.status === 'open')
  return (
    <Section title="Cobranças" note={open ? undefined : `Plano ${plan}. A próxima cobrança aparece aqui 10 dias antes de vencer.`}>
      {open && (open.claimed_at
        ? <Notice title="Pagamento em conferência"><p>Assim que o Pix for confirmado, o plano {plan} é liberado. Você não precisa fazer mais nada.</p></Notice>
        : canPay && <Pay invoice={open} amount={recurrence.amount_cents} plan={plan} onChange={onChange} />)}
      <ul className="rows">
        {invoices.map((i) => (
          <li key={i.charge_id} className="row">
            <div>
              <span className="row-title">{cents(recurrence.amount_cents)}</span>
              <span className="row-sub">Vencimento em {day(i.due)}</span>
            </div>
            <div className="row-end"><p>{standing(i)}</p></div>
          </li>
        ))}
      </ul>
      {canPay && (
        <div>
          <Confirm
            kind="outline" label="Cancelar renovação" confirmLabel="Cancelar renovação" busy={cancel.busy} onConfirm={cancel.run}
            question="Não haverá mais cobranças. O que já foi pago vale até o fim do período."
          />
        </div>
      )}
      <Failure error={cancel.error} />
    </Section>
  )
}

function Pay({ invoice, amount, plan, onChange }) {
  const [copied, setCopied] = useState(false)
  const copy = useAction(async () => {
    await navigator.clipboard.writeText(invoice.pix_code)
    setCopied(true)
  })
  const claim = useAction(async () => {
    await billing.claim(invoice.charge_id)
    onChange()
  })
  return (
    <div className="pay">
      {invoice.qr && <QR {...invoice.qr} label="Código QR do Pix" />}
      <div>
        <p className="row-title">{cents(amount)} pelo plano {plan}, até {day(invoice.due)}</p>
        <p>Aponte a câmera do aplicativo do banco para o código, ou copie e cole. O valor já vem preenchido.</p>
        <div className="ways">
          <Button onClick={copy.run}>{copied ? 'Código copiado' : 'Copiar código Pix'}</Button>
          <Button kind="solid" busy={claim.busy} busyLabel="Avisando…" onClick={claim.run}>Já paguei</Button>
        </div>
        <Failure error={copy.error || claim.error} />
      </div>
    </div>
  )
}

// Payer asks who the charge is for.
export function Payer({ plan, interval, price, starts, onDone, onCancel }) {
  const { user } = useSession()
  const [form, setForm] = useState({ name: '', email: user.email })
  const set = (key) => (e) => setForm({ ...form, [key]: e.target.value })
  const buy = useAction(async () => {
    await billing.checkout(plan.id, interval, form)
    onDone()
  })
  return (
    <form className="form" onSubmit={(e) => { e.preventDefault(); buy.run() }}>
      <p>{cents(price)} por {interval === 'monthly' ? 'mês' : 'ano'}, por Pix. {starts ? `A primeira cobrança vence em ${lastDay(starts)}, quando termina o que você já tem.` : 'A primeira cobrança vence hoje.'}</p>
      <Field label="Nome ou empresa de quem paga">
        <input required autoFocus autoComplete="organization" maxLength={120} value={form.name} onChange={set('name')} />
      </Field>
      <Field label="E-mail para as cobranças">
        <input type="email" required autoComplete="email" value={form.email} onChange={set('email')} />
      </Field>
      <Failure error={buy.error} />
      <div className="row-end">
        <Button type="submit" kind="solid" busy={buy.busy} busyLabel="Gerando a cobrança…">Gerar cobrança</Button>
        <Button kind="quiet" onClick={onCancel}>Voltar</Button>
      </div>
    </form>
  )
}

// Receipts is where whoever sells Tract confirms what arrived in the bank.
export function Receipts({ plans, canConfirm, onChange }) {
  const state = useLoad(billing.receipts, [])
  const changed = () => { state.reload(); onChange() }
  return (
    <Section title="Cobranças dos clientes" note="Só quem opera este servidor vê esta lista. É a confirmação que libera o plano.">
      {canConfirm && state.data?.receipts.some((r) => r.status === 'open') && <Statement onChange={changed} />}
      <Loaded state={state} rows={2}>
        {({ receipts }) => (receipts.length === 0
          ? <Empty title="Nenhuma cobrança ainda">Quando um cliente escolher um plano, a cobrança aparece aqui.</Empty>
          : <ul className="rows">{receipts.map((r) => <Receipt key={r.charge_id} receipt={r} plans={plans} canConfirm={canConfirm} onChange={changed} />)}</ul>)}
      </Loaded>
    </Section>
  )
}

function Receipt({ receipt, plans, canConfirm, onChange }) {
  const { recurrence: rec, status, charge_id: id, claimed_at: claimed, settled_at: settled } = receipt
  const settle = useAction(async (next) => {
    await billing.settle(id, next)
    onChange()
  })
  const plan = plans.find((p) => p.id === rec.plan_id)?.name || rec.plan_id
  return (
    <li className="row">
      <div>
        <span className="row-title">{cents(rec.amount_cents)} de {rec.payer.name}</span>
        <span className="row-sub">Plano {plan}, vencimento em {day(receipt.due)}. {rec.payer.email}</span>
        <span className="row-sub">Identificador no Pix: <code>{id}</code></span>
        {status === 'open' && claimed && <span className="row-sub">Avisou que pagou em {localDate(claimed)}</span>}
        {status === 'paid' && <span className="row-sub">Confirmada em {localDate(settled)}</span>}
      </div>
      <div className="row-end">
        <p>{status === 'open' && claimed ? 'Conferir no banco' : standing(receipt)}</p>
        {canConfirm && status === 'open' && (
          <Confirm label="Recebi" question={`O Pix de ${cents(rec.amount_cents)} caiu na sua conta?`} confirmLabel="Sim, recebi" busy={settle.busy} onConfirm={() => settle.run('paid')} />
        )}
        {canConfirm && status === 'open' && claimed && <Button kind="quiet" busy={settle.busy} onClick={() => settle.run('open')}>Não caiu</Button>}
        {canConfirm && status === 'paid' && (
          <Confirm label="Devolvi" question="O cliente perde o período que esta cobrança pagou, e as próximas param." confirmLabel="Registrar devolução" busy={settle.busy} onConfirm={() => settle.run('returned')} />
        )}
      </div>
      <Failure error={settle.error} />
    </li>
  )
}
