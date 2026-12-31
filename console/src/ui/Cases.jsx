import { useRef, useState } from 'react'
import { recon } from '../api.js'
import { atStake, batches, headline } from '../cases.js'
import { entryTitle, lineTitle } from '../entries.js'
import { day, money, moment, number, plural } from '../format.js'
import { href } from '../router.js'
import { useSession } from '../session.jsx'
import { useLoad } from './hooks.js'
import { Button, Choice, Empty, Failure, LinkButton, Loading } from './parts.jsx'
import { Decision, Resolve } from './Resolve.jsx'

const PAGE = 50

// Money is the answer to "does it add up?": what is out of place, in money and in which
// direction, before any list.
export function Money({ summary, action }) {
  const { open, totals, offsetting } = summary
  if (open === 0) return null
  // Doubts about a date or about which entry is right have no money in them.
  const title = totals.length > 0 ? headline(summary) : 'Há dúvidas, mas nenhum dinheiro fora do lugar'
  return (
    <div className="money">
      <div>
        <h2>{title}</h2>
        <p>
          {offsetting && 'As diferenças se anulam no total e por isso não aparecem no saldo. '}
          {plural(open, 'caso aberto', 'casos abertos')} para decidir.
        </p>
        {action}
      </div>
      {totals.length > 0 && (
        <dl className="sums">
          {totals.map((t) => (
            <div key={t.label + t.currency} className="odd">
              <dt>{t.label}</dt>
              <dd>{money(t.amount, t.currency)}</dd>
            </div>
          ))}
        </dl>
      )}
    </div>
  )
}

// Cases is the list to work through. One decision closes everything the same mistake left.
export function Cases({ run, summary, onChange }) {
  const { canWrite } = useSession()
  const [status, setStatus] = useState('open')
  const [pages, setPages] = useState(1)
  const [said, setSaid] = useState('')
  const state = useLoad(async () => {
    const lists = await Promise.all(
      Array.from({ length: pages }, (_, i) => recon.cases(run.run_id, { status, limit: PAGE, offset: i * PAGE })))
    return { cases: lists.flat(), more: lists.at(-1).length === PAGE }
  }, [run.run_id, status, pages])
  const reload = useRef(state.reload)
  reload.current = state.reload

  const decide = async (item, decision, note) => {
    let changed = 0
    for (const ids of batches(item.exception_ids)) {
      changed += (await recon.resolveMany(run.run_id, ids, decision, note)).changed
    }
    setSaid(changed > 0 ? `Caso ${decision === 'ignored' ? 'dispensado' : 'resolvido'}: ${item.title}.` : 'Outra pessoa já tinha decidido este caso.')
    reload.current()
    onChange()
  }

  return (
    <>
      <Choice
        label="Situação" value={status} onChange={(v) => { setStatus(v); setPages(1); setSaid('') }}
        options={[['open', `Abertos (${number(summary.open)})`], ['decided', `Decididos (${number(summary.decided)})`]]}
      />
      <p className="note" role="status">{said}</p>
      {state.loading ? <Loading label="Carregando os casos" /> : state.error ? <Failure error={state.error} onRetry={state.retry} /> : (
        <>
          {state.data.cases.length > 0 ? (
            <ul className="cases">
              {state.data.cases.map((c) => <Case key={c.case_id} item={c} canWrite={canWrite} onDecide={(...args) => decide(c, ...args)} />)}
            </ul>
          ) : status === 'open' ? (
            <Empty title="Nada em aberto" action={<LinkButton kind="solid" href={href('conciliacoes', run.run_id)}>Ir para o fechamento</LinkButton>}>
              Tudo desta conciliação foi decidido. O próximo passo é assinar o fechamento.
            </Empty>
          ) : <p className="note">Nenhum caso decidido ainda.</p>}
          {state.data.more && <Button onClick={() => setPages(pages + 1)}>Mostrar mais casos</Button>}
        </>
      )}
    </>
  )
}

function Case({ item, canWrite, onDecide }) {
  const [resolving, setResolving] = useState(false)
  const amount = atStake(item)
  const { decision } = item
  return (
    <li className="case">
      <div className="case-head">
        <h3>{item.title}</h3>
        {amount && <p className="case-amount"><span className={item.status === 'open' ? 'flagged' : ''}>{amount}</span></p>}
      </div>
      <p>{item.explanation}</p>
      <div className="case-sides">
        <Side name="Extrato" tone="paper" rows={item.statement} count={item.statement_count} title={lineTitle} />
        <Side name="Livro" tone="carbon" rows={item.ledger} count={item.ledger_count} title={entryTitle} />
      </div>
      {item.status === 'open' && (
        <p className="note">{item.suggestion}{item.severity === 'high' && ' Enquanto estiver aberto, o fechamento não pode ser assinado.'}</p>
      )}
      {item.status !== 'open' && decision && <Decision status={decision.status} resolution={decision.resolution} by={decision.resolved_by} at={moment(decision.resolved_at)} />}
      {item.status === 'open' && canWrite && (resolving
        ? <Resolve onDecide={onDecide} onCancel={() => setResolving(false)} />
        : <Button onClick={() => setResolving(true)}>Resolver<span className="visually-hidden">: {item.title}</span></Button>)}
    </li>
  )
}

// Side is what one of the two says. An empty one is the point of the case, so it is drawn.
function Side({ name, tone, rows, count, title }) {
  return (
    <div className="case-side">
      <h4>{name}</h4>
      {count === 0 && <p className="side gap"><span className="flagged">Nada {tone === 'paper' ? 'no extrato' : 'no livro'}</span></p>}
      {rows.length > 0 && (
        <ul>
          {rows.map((row) => {
            const text = title(row)
            return (
              <li key={row.id} className={`side ${tone}`}>
                <span className="side-ref">{text}</span>
                <span className="side-text">{row.description !== text && row.description}</span>
                <span className="side-date">{day(row.occurred_at)}</span>
                <span className="side-amount">{money(row.amount, row.currency)}</span>
              </li>
            )
          })}
        </ul>
      )}
      {count > rows.length && <p className="note">E mais {number(count - rows.length)}.</p>}
    </div>
  )
}
