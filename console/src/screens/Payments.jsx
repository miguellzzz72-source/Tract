import { useEffect, useId, useState } from 'react'
import { recon } from '../api.js'
import { entryLabel } from '../entries.js'
import { day, isZero, money, plural } from '../format.js'
import { asked as askedAt, bookStates, expected, firstDay, inOrder, isOpen, kept, methodName, movements, paymentStatuses, share } from '../payments.js'
import { href } from '../router.js'
import { useLoad } from '../ui/hooks.js'
import { Button, Empty, Failure, Field, LinkButton, Loaded, Loading, Page, Section } from '../ui/parts.jsx'

const PAGE = 50
const none = { search: '', status: '', source_id: '', days: 0 }

export function Payments() {
  const sources = useLoad(() => recon.sources(), [])
  return (
    <Page title="Pagamentos" lead="Todos os provedores em um lugar só: o que entrou, o que custou e o que ainda falta receber.">
      <Loaded state={sources}>{(list) => <Search sources={list} />}</Loaded>
    </Page>
  )
}

function Search({ sources }) {
  const [filter, setFilter] = useState(none)
  const [typed, setTyped] = useState('')
  const [pages, setPages] = useState(1)
  const change = (part) => { setFilter((old) => ({ ...old, ...part })); setPages(1) }
  // One search when the typing stops, not one for each letter.
  useEffect(() => {
    const later = setTimeout(() => typed.trim() !== filter.search && change({ search: typed.trim() }), 350)
    return () => clearTimeout(later)
  }, [typed, filter.search])

  const asked = { search: filter.search, status: filter.status, source_id: filter.source_id, from: firstDay(filter.days) }
  const key = JSON.stringify(asked)
  const totals = useLoad(() => recon.paymentSummary(asked), [key])
  const state = useLoad(async () => {
    const lists = await Promise.all(Array.from({ length: pages }, (_, i) => recon.payments({ ...asked, limit: PAGE, offset: i * PAGE })))
    return { key, payments: lists.flat(), more: lists.at(-1).length === PAGE }
  }, [key, pages])
  const narrowed = key !== JSON.stringify({ search: '', status: '', source_id: '', from: '' })
  const names = new Map(sources.map((s) => [s.source_id, s.name]))
  // For a moment after a change, what is loaded still answers the last question.
  const nothing = state.data?.key === key && state.data.payments.length === 0

  if (nothing && !narrowed && !typed) {
    return (
      <Empty title="Nenhum pagamento ainda" action={<LinkButton kind="solid" href={href('fontes', null, { nova: '1' })}>Conectar provedor</LinkButton>}>
        Conecte Asaas, Pagar.me, Mercado Pago, Stripe ou AbacatePay, e os pagamentos aparecem aqui juntos. Extratos de banco ficam em Conciliações.
      </Empty>
    )
  }
  return (
    <>
      <Totals state={totals} />
      <Section>
        <form className="filters" role="search" onSubmit={(e) => { e.preventDefault(); change({ search: typed.trim() }) }}>
          <Field label="Buscar" hint="Pedido, código do pagamento, descrição ou valor pago.">
            <input type="search" maxLength={200} value={typed} onChange={(e) => setTyped(e.target.value)} />
          </Field>
          <Field label="Situação">
            <select value={filter.status} onChange={(e) => change({ status: e.target.value })}>
              <option value="">Todas</option>
              {Object.entries(paymentStatuses).map(([value, name]) => <option key={value} value={value}>{name}</option>)}
            </select>
          </Field>
          <Field label="Fonte">
            <select value={filter.source_id} onChange={(e) => change({ source_id: e.target.value })}>
              <option value="">Todas</option>
              {sources.map((s) => <option key={s.source_id} value={s.source_id}>{s.name}</option>)}
            </select>
          </Field>
          <Field label="Período">
            <select value={filter.days} onChange={(e) => change({ days: Number(e.target.value) })}>
              <option value={0}>Desde o início</option>
              <option value={7}>Últimos 7 dias</option>
              <option value={30}>Últimos 30 dias</option>
              <option value={90}>Últimos 90 dias</option>
            </select>
          </Field>
        </form>
        {state.loading ? <Loading label="Carregando os pagamentos" /> : state.error ? <Failure error={state.error} onRetry={state.retry} /> : nothing ? (
          <div className="none">
            <p>Nenhum pagamento com esses filtros.</p>
            <Button onClick={() => { setTyped(''); setFilter(none); setPages(1) }}>Limpar filtros</Button>
          </div>
        ) : (
          <>
            <ul className="rows payments">
              {state.data.payments.map((p) => <Payment key={`${p.source_id} ${p.payment_id} ${p.currency}`} payment={p} source={names.get(p.source_id)} />)}
            </ul>
            {state.data.more && <Button onClick={() => setPages(pages + 1)}>Mostrar mais pagamentos</Button>}
          </>
        )}
      </Section>
    </>
  )
}

// Totals reads like a receipt: what came in, what was taken out of it, what is left.
function Totals({ state }) {
  if (state.error) return <Failure error={state.error} onRetry={state.retry} />
  if (state.loading) return <Loading label="Somando" rows={2} />
  return state.data.map((t) => {
    const less = (value) => money(value.startsWith('-') ? value.slice(1) : `-${value}`, t.currency)
    return (
      <div key={t.currency} className="receipts">
        <dl className="sums receipt">
          <div><dt>{plural(t.count, 'pagamento', 'pagamentos')}</dt><dd>{money(t.gross, t.currency)}</dd></div>
          {!isZero(t.fee) && <div><dt>Taxas {share(t.fee, t.gross) && `(${share(t.fee, t.gross)})`}</dt><dd>{less(t.fee)}</dd></div>}
          {!isZero(t.refunded) && <div><dt>Estornos</dt><dd>{less(t.refunded)}</dd></div>}
          {!isZero(t.disputed) && <div><dt>Contestações</dt><dd>{less(t.disputed)}</dd></div>}
          {!isZero(t.other) && <div><dt>Outros ajustes</dt><dd>{money(t.other, t.currency)}</dd></div>}
          <div className="sum"><dt>Fica com você</dt><dd>{money(t.net, t.currency)}</dd></div>
        </dl>
        {[t.receivable, t.pending, t.overdue].some((v) => !isZero(v)) && (
          <dl className="to-come">
            {!isZero(t.receivable) && <div><dt>A receber do provedor</dt><dd>{money(t.receivable, t.currency)}</dd></div>}
            {!isZero(t.pending) && <div><dt>Aguardando pagamento</dt><dd>{money(t.pending, t.currency)}</dd></div>}
            {!isZero(t.overdue) && <div><dt>Vencido</dt><dd>{money(t.overdue, t.currency)}</dd></div>}
          </dl>
        )}
      </div>
    )
  })
}

function Payment({ payment: p, source }) {
  const [shown, setShown] = useState(false)
  const id = useId()
  const title = p.reference || p.description || p.payment_id
  const open = isOpen(p)
  const about = [source, methodName(p.method), day(p.occurred_at)].filter(Boolean).join(', ')
  return (
    <li>
      <button type="button" className="payment" aria-expanded={shown} aria-controls={id} onClick={() => setShown(!shown)}>
        <span>
          <span className="row-title">{title}</span>
          <span className="row-sub">{about}</span>
        </span>
        <span className="payment-state">
          <span>{paymentStatuses[p.status] || p.status}</span>
          {open ? <span className="row-sub">{expected(p)}</span>
            : <span className={p.book === 'missing' ? 'flagged' : 'row-sub'}>{bookStates[p.book] || p.book}</span>}
        </span>
        <span className="payment-money">
          <span className="row-title">{money(open ? p.open : p.gross, p.currency)}</span>
          <span className="row-sub">{open ? (p.status === 'failed' ? 'não entrou' : 'ainda não entrou') : isZero(p.open) ? kept(p) : `faltam ${money(p.open, p.currency)}`}</span>
        </span>
      </button>
      {shown && (
        <div id={id} className="payment-lines">
          {p.movements.length > 0 && <dl className="signals">
            {inOrder(p.movements).map((m) => (
              <div key={m.record_id}>
                <dt>{movements[m.movement] || m.movement}</dt>
                <dd>
                  {day(m.occurred_at)}, {(bookStates[m.book] || m.book).toLowerCase()}
                  {m.ledger_entries.length > 0 && `: ${m.ledger_entries.map(entryLabel).join('; ')}`}
                </dd>
                <dd className="points">{money(m.amount, p.currency)}</dd>
              </div>
            ))}
          </dl>}
          {!open && !isZero(p.open) && <p>Ainda faltam {money(p.open, p.currency)} em parcelas. A próxima {expected(p) || 'não tem data'}.</p>}
          <p className="note">Código no provedor: <span className="code">{p.payment_id}</span>. {askedAt(p)}</p>
        </div>
      )}
    </li>
  )
}
