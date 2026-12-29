import { useId, useState } from 'react'
import { recon } from '../api.js'
import { day, distance, isZero, money, subtract } from '../format.js'
import { isDerived } from '../records.js'
import { href } from '../router.js'
import { pairStatuses, signalDetail, signalNames } from '../texts.js'
import { useAction } from './hooks.js'
import { Button, Failure } from './parts.jsx'

// Pair puts the two sides next to each other, statement on paper and book on graphite,
// touching when they agree and apart when somebody still has to say so.
export function Pair(props) {
  return props.pair.internal_ids?.length ? <Matched {...props} /> : <Alone {...props} />
}

function Statement({ pair, record, currency }) {
  const id = record?.external_id || pair.external_id
  const title = record?.reference || (isDerived(id) && record?.description) || id
  return (
    <span className="side paper">
      <span className="visually-hidden">Extrato: </span>
      <span className="side-ref">{title}</span>
      <span className="side-text">{record?.description !== title && record?.description}</span>
      <span className="side-date">{day(record?.occurred_at)}</span>
      <span className="side-amount">{record ? money(record.amount, currency) : ''}</span>
    </span>
  )
}

// Alone is a line nothing in the book answers. The other side stays empty.
function Alone(props) {
  return (
    <li className="pair unmatched">
      <div className="pair-face">
        <Statement {...props} />
        <span className="side gap"><span className="flagged">Sem lançamento no livro</span></span>
        <span className="pair-status"><a href={href('achados', props.pair.run_id)}>Ver achado</a></span>
      </div>
    </li>
  )
}

function Matched({ pair, record, currency, canReview, onReview }) {
  const [open, setOpen] = useState(false)
  const id = useId()
  const differs = !isZero(pair.amount_diff)
  const pending = pair.status === 'review' || pair.status === 'ambiguous'
  const bookAmount = record && subtract(record.amount, pair.amount_diff)
  const entries = pair.internal_ids.length

  return (
    <li className={`pair ${pair.status}`}>
      <button type="button" className="pair-face" aria-expanded={open} aria-controls={id} onClick={() => setOpen(!open)}>
        <Statement pair={pair} record={record} currency={currency} />
        <span className="side carbon">
          <span className="visually-hidden">Livro: </span>
          <span className="side-ref">{entries > 1 ? `${entries} lançamentos` : 'Lançamento'}</span>
          <span className="side-text">{pair.time_diff_sec ? `a ${distance(pair.time_diff_sec)}` : 'mesma data'}</span>
          <span className="side-amount">{bookAmount ? money(bookAmount, currency) : ''}</span>
          {differs && <span className="side-diff flagged">Diferença de {money(pair.amount_diff, currency)}</span>}
        </span>
        <span className="pair-status">
          <span>{pairStatuses[pair.status] || pair.status}</span>
          <span className="pair-toggle">{open ? 'Fechar' : 'Por quê?'}</span>
        </span>
      </button>
      {open && <Evidence id={id} pair={pair} canReview={canReview && pending} onReview={onReview} />}
    </li>
  )
}

function Evidence({ id, pair, canReview, onReview }) {
  const review = useAction(async (decision) => {
    await recon.reviewPair(pair.pair_id, decision)
    onReview()
  })
  return (
    <div id={id} className="evidence">
      <p>
        <strong>{pair.score} de 100 pontos.</strong>{' '}
        {pair.status === 'ambiguous' ? 'Outro lançamento combina igualmente bem.' : pair.status === 'review' ? 'Abaixo de 85, alguém precisa conferir.' : ''}
      </p>
      <dl className="signals">
        {pair.signals?.map((s, i) => (
          <div key={i}>
            <dt>{signalNames[s.name] || s.name}</dt>
            <dd>{signalDetail(s.detail)}</dd>
            <dd className="points">{s.points > 0 ? `+${s.points}` : String(s.points).replace('-', '−')}</dd>
          </div>
        ))}
      </dl>
      <p className="note">Lançamento: <code>{pair.internal_ids.join(', ')}</code></p>
      {pair.reviewed_by && <p className="note">{pairStatuses[pair.status]} por {pair.reviewed_by}.</p>}
      {canReview && (
        <div className="actions">
          <Button kind="solid" busy={review.busy} onClick={() => review.run('confirmed')}>Confirmar par</Button>
          <Button busy={review.busy} onClick={() => review.run('rejected')}>Rejeitar par</Button>
        </div>
      )}
      <Failure error={review.error} />
    </div>
  )
}
