import { plural } from '../format.js'

// Balance draws one pass as the two bands of the mark: the statement above, what the
// book answered below. Each segment is as wide as its share of the lines. The accent
// marks only what has no pair.
export function Balance({ run, legend }) {
  const parts = [
    ['matched', run.matched, 'conciliada', 'conciliadas'],
    ['review', run.review + run.ambiguous, 'a revisar', 'a revisar'],
    ['unmatched', run.unmatched, 'sem par', 'sem par'],
  ].filter(([, n]) => n > 0)
  const total = run.record_count || 1
  const label = `${plural(run.record_count, 'linha', 'linhas')}: ${parts.map(([, n, one, many]) => `${n} ${n === 1 ? one : many}`).join(', ')}`
  return (
    <div className="balance">
      <div className="balance-bands" role="img" aria-label={label}>
        <div className="balance-band statement"><i style={{ flexGrow: total }} /></div>
        <div className="balance-band book">
          {parts.map(([key, n]) => <i key={key} className={key} style={{ flexGrow: n }} />)}
        </div>
      </div>
      {legend ? (
        <ul className="balance-legend" aria-hidden="true">
          <li>{plural(run.record_count, 'linha no extrato', 'linhas no extrato')}</li>
          {parts.map(([key, n, one, many]) => <li key={key} className={key}>{n} {n === 1 ? one : many}</li>)}
        </ul>
      ) : <p className="balance-note" aria-hidden="true">{label}</p>}
    </div>
  )
}
