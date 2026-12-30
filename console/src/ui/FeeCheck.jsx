import { recon } from '../api.js'
import { day, money, plural } from '../format.js'
import { href } from '../router.js'
import { useLoad } from './hooks.js'
import { Failure, LinkButton, Loading, Notice, Section } from './parts.jsx'

// Only what differs from the contract is listed; the rest is counted.
export function FeeCheck({ run }) {
  const state = useLoad(() => recon.runFees(run.run_id), [run])
  return (
    <Section title="Conferência de taxas">
      {state.loading ? <Loading rows={2} /> : state.error ? <Failure error={state.error} onRetry={state.retry} />
        : <Report {...state.data} sourceId={run.source_id} />}
    </Section>
  )
}

function Report({ report, currency, sourceId }) {
  if (!report) {
    return (
      <>
        <p className="note">Cadastre as taxas contratadas desta fonte para saber se algo foi cobrado a mais.</p>
        <div><LinkButton href={href('fontes', sourceId)}>Cadastrar taxas</LinkButton></div>
      </>
    )
  }
  const value = (amount) => money(amount, currency)
  const clean = report.over.length === 0 && report.late.length === 0
  return (
    <>
      <p>
        {plural(report.sales_checked, 'venda conferida', 'vendas conferidas')} na taxa
        {report.terms_checked > 0 && ` e ${report.terms_checked} no prazo`}.
      </p>
      {report.over.length > 0 && (
        <Notice tone="flag" title={`Cobrado a mais: ${value(report.overcharged_total)}`}>
          <p>{plural(report.over.length, 'venda', 'vendas')} com taxa acima do contrato.</p>
        </Notice>
      )}
      <Fees title="Taxa acima do contrato" findings={report.over} value={value} />
      {report.late.length > 0 && (
        <>
          <h3>Repasse fora do prazo: {value(report.late_total)}</h3>
          <ul className="rows">
            {report.late.map((f) => (
              <li key={f.record_id} className="row">
                <div>
                  <span className="row-title">{f.reference || f.method}</span>
                  <span className="row-sub">{f.method}. Vendido em {day(f.sold_on)}, vencia em {day(f.due_on)}, pago em {day(f.paid_on)}.</span>
                </div>
                <p className="row-end">{value(f.gross)}, {plural(f.days_late, 'dia', 'dias')} de atraso</p>
              </li>
            ))}
          </ul>
        </>
      )}
      {clean && report.sales_checked > 0 && <Notice title="Nada acima do contrato nas vendas conferidas" />}
      <Fees title="Taxa abaixo do contrato" findings={report.under} value={value} />
      <Unchecked lines={report.unchecked} />
    </>
  )
}

function Fees({ title, findings, value }) {
  if (findings.length === 0) return null
  return (
    <>
      <h3>{title}</h3>
      <ul className="rows">
        {findings.map((f) => (
          <li key={f.record_id} className="row">
            <div>
              <span className="row-title">{f.reference || f.method}</span>
              <span className="row-sub">{f.method}. Venda de {value(f.gross)}. Cobrado {value(f.charged)}, contrato {value(f.expected)}.</span>
            </div>
            <p className="row-end">{value(f.difference)}</p>
          </li>
        ))}
      </ul>
    </>
  )
}

// What could not be checked is said, so silence is not read as "all correct".
function Unchecked({ lines }) {
  if (lines.length === 0) return null
  const counts = new Map()
  for (const { check, reason } of lines) {
    const key = `${check === 'taxa' ? 'Taxa' : 'Prazo'}: ${reason}`
    counts.set(key, (counts.get(key) || 0) + 1)
  }
  return (
    <details className="options">
      <summary>{plural(lines.length, 'conferência não foi possível', 'conferências não foram possíveis')}</summary>
      <ul>
        {[...counts].map(([reason, n]) => <li key={reason}>{reason} ({n})</li>)}
      </ul>
    </details>
  )
}
