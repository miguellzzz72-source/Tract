import { useState } from 'react'
import { ledger } from '../api.js'
import { moment } from '../format.js'
import { amount, balance, parseAmount, place, placeName, precisions, refundable, settled, statuses } from '../ledger.js'
import { href } from '../router.js'
import { useSession } from '../session.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { Button, Confirm, Denied, Empty, Failure, Field, LinkButton, Loaded, Page, Section } from '../ui/parts.jsx'

export const LEDGER = 'livro'
const PAGE = 50

export function Ledger({ id }) {
  const { can } = useSession()
  const [adding, setAdding] = useState(false)
  const [version, setVersion] = useState(0)
  if (!can('transactions:read')) return <Page title="Livro próprio"><Denied what="O livro é visível para os donos da conta." /></Page>
  const write = can('transactions:write')
  return (
    <Page
      title="Livro próprio" lead="Quanto há em cada lugar e cada movimento entre eles. O dinheiro sempre sai de um lugar e entra em outro."
      action={write && !adding && <Button kind="solid" onClick={() => setAdding(true)}>Nova transação</Button>}
    >
      <Book key={id || ''} only={id} version={version} write={write} adding={adding} onDone={() => setAdding(false)} onChange={() => setVersion((v) => v + 1)} />
    </Page>
  )
}

function Book({ only, version, write, adding, onDone, onChange }) {
  const [status, setStatus] = useState('')
  const [pages, setPages] = useState(1)
  const balances = useLoad(ledger.balances, [version])
  const state = useLoad(async () => {
    const lists = await Promise.all(Array.from({ length: pages }, (_, i) => ledger.transactions({ status, place: only, limit: PAGE, offset: i * PAGE })))
    return { list: lists.flat(), more: lists.at(-1).length === PAGE }
  }, [version, status, pages])
  const places = balances.data || []
  const empty = state.data?.list.length === 0 && !status && !only

  return (
    <>
      {adding && <Record places={places} onDone={onDone} onRecorded={() => { onDone(); onChange() }} />}
      {empty && !adding && (
        <Empty title="O livro está vazio" action={<LinkButton href={href('chaves')}>Criar uma chave para o seu sistema</LinkButton>}>
          Registre a primeira transação aqui, ou deixe o seu sistema registrar pela API. Uma venda, por exemplo, sai de “clientes” e entra em “caixa”.
        </Empty>
      )}
      {places.length > 0 && !only && <Places places={places} precision={precisions(state.data?.list || [])} />}
      {!empty && (
        <Section
          title={only ? `Movimentos de ${placeName(only, places)}` : 'Transações'}
          action={only
            ? <a href={href(LEDGER)}>Ver todas</a>
            : (
              <select aria-label="Situação" className="compact" value={status} onChange={(e) => { setStatus(e.target.value); setPages(1) }}>
                <option value="">Todas</option>
                {['APPLIED', 'INFLIGHT', 'REJECTED', 'QUEUED'].map((s) => <option key={s} value={s}>{statuses[s]}</option>)}
              </select>
            )}
        >
          <Loaded state={state}>
            {({ list, more }) => (list.length === 0
              ? <p>Nenhuma transação aqui.</p>
              : (
                <>
                  <ul className="rows">
                    {list.map((t) => <Entry key={t.transaction_id} entry={t} list={list} places={places} only={only} write={write} onChange={onChange} />)}
                  </ul>
                  {more && <div><Button onClick={() => setPages(pages + 1)}>Mostrar mais</Button></div>}
                </>
              ))}
          </Loaded>
        </Section>
      )}
    </>
  )
}

function Places({ places, precision }) {
  return (
    <Section title="Saldos">
      <ul className="places">
        {places.map((b) => (
          <li key={b.balance_id}>
            <a href={href(LEDGER, b.balance_id)}>
              <span>{placeName(b.balance_id, places)}</span>
              <b>{balance(b.balance, precision[b.currency], b.currency)}</b>
              {Number(b.inflight_balance) !== 0 && <small>{balance(b.inflight_balance, precision[b.currency], b.currency)} em reserva</small>}
            </a>
          </li>
        ))}
      </ul>
    </Section>
  )
}

function Entry({ entry: t, list, places, only, write, onChange }) {
  const act = useAction(async (run) => {
    await run()
    onChange()
  })
  const waiting = t.status === 'INFLIGHT' && !settled(t, list)
  const inward = only && t.destination === only
  return (
    <li className="row">
      <div>
        <span className="row-title">{t.description || t.reference}</span>
        <span className="row-sub">De {placeName(t.source, places)} para {placeName(t.destination, places)}, {moment(t.created_at)}</span>
        <span className="row-sub">Referência <code>{t.reference}</code></span>
      </div>
      <div className="row-end">
        <p className="entry-amount"><b>{only && !inward ? '−' : ''}{amount(t)}</b><span>{waiting || t.status !== 'INFLIGHT' ? statuses[t.status] || t.status : 'Reserva resolvida'}</span></p>
        {write && waiting && (
          <>
            <Button busy={act.busy} onClick={() => act.run(() => ledger.settle(t.transaction_id, 'commit'))}>Confirmar</Button>
            <Confirm label="Cancelar reserva" question="O valor volta para onde estava." confirmLabel="Cancelar reserva" busy={act.busy} onConfirm={() => act.run(() => ledger.settle(t.transaction_id, 'void'))} />
          </>
        )}
        {write && refundable(t, list) && (
          <Confirm label="Estornar" question={`Devolver ${amount(t)} para ${placeName(t.source, places)}?`} confirmLabel="Estornar" busy={act.busy} onConfirm={() => act.run(() => ledger.refund(t.transaction_id))} />
        )}
      </div>
      <Failure error={act.error} />
    </li>
  )
}

const fresh = () => `painel-${new Date().toISOString().slice(0, 10)}-${Math.random().toString(36).slice(2, 7)}`

// Record writes one transaction. The account decides whether money may leave a place that has none.
function Record({ places, onDone, onRecorded }) {
  const [form, setForm] = useState(() => ({ source: '', destination: '', amount: '', description: '', reference: fresh(), outside: false, hold: false }))
  const [checked, setChecked] = useState(false)
  const set = (field) => (e) => setForm({ ...form, [field]: e.target.type === 'checkbox' ? e.target.checked : e.target.value })
  const value = parseAmount(form.amount)
  const save = useAction(async () => {
    const done = await ledger.record({
      source: place(form.source), destination: place(form.destination), amount: value, precision: 100, currency: 'BRL',
      description: form.description.trim(), reference: form.reference.trim(), allow_overdraft: form.outside, inflight: form.hold, skip_queue: true,
    })
    onRecorded(done)
  })
  return (
    <Section split title="Nova transação">
      <form className="form" onSubmit={(e) => { e.preventDefault(); setChecked(true); if (value) save.run() }}>
        <datalist id="places">{places.filter((b) => b.indicator).map((b) => <option key={b.balance_id} value={b.indicator.slice(1)} />)}</datalist>
        <div className="pair-fields">
          <Field label="Sai de" hint="Um nome novo cria o saldo."><input required autoFocus list="places" maxLength={80} autoComplete="off" value={form.source} onChange={set('source')} /></Field>
          <Field label="Entra em"><input required list="places" maxLength={80} autoComplete="off" value={form.destination} onChange={set('destination')} /></Field>
        </div>
        <Field label="Valor em reais" error={checked && !value && 'Escreva um valor, como 1.234,56.'}>
          <input inputMode="decimal" required maxLength={20} value={form.amount} onChange={set('amount')} />
        </Field>
        <Field label="Descrição"><input required maxLength={200} value={form.description} onChange={set('description')} /></Field>
        <Field label="Referência" hint="O número do pedido, por exemplo. A mesma referência não entra duas vezes.">
          <input required maxLength={120} value={form.reference} onChange={set('reference')} />
        </Field>
        <div>
          <label className="check"><input type="checkbox" checked={form.outside} onChange={set('outside')} />O dinheiro vem de fora, e o saldo de origem pode ficar negativo</label>
          <label className="check"><input type="checkbox" checked={form.hold} onChange={set('hold')} />Só reservar agora e confirmar depois</label>
        </div>
        <Failure error={save.error} />
        <div className="actions">
          <Button type="submit" kind="solid" busy={save.busy} busyLabel="Registrando…">Registrar</Button>
          <Button kind="quiet" onClick={onDone}>Cancelar</Button>
        </div>
      </form>
    </Section>
  )
}
