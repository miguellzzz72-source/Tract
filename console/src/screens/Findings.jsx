import { useRef, useState } from 'react'
import { entryLabel } from '../entries.js'
import { recon } from '../api.js'
import { hasCases } from '../cases.js'
import { day, moment, money, plural } from '../format.js'
import { loadRecords } from '../records.js'
import { go, href } from '../router.js'
import { useSession } from '../session.jsx'
import { outcome, toggle } from '../selection.js'
import { findingExplanation, findingKinds, severities } from '../texts.js'
import { Bulk } from '../ui/Bulk.jsx'
import { Cases, Money } from '../ui/Cases.jsx'
import { Decision, Resolve } from '../ui/Resolve.jsx'
import { useLoad } from '../ui/hooks.js'
import { Button, Choice, Empty, Failure, Field, LinkButton, Loaded, Loading, Notice, Page, Section } from '../ui/parts.jsx'

const PAGE = 100

export function Findings({ runId }) {
  const state = useLoad(async () => {
    const [runs, sources] = await Promise.all([recon.runs({ status: 'completed', limit: 100 }), recon.sources()])
    // A link may name a pass older than the list.
    if (runId && !runs.some((r) => r.run_id === runId)) runs.unshift(await recon.run(runId))
    return { runs, sources }
  }, [runId])
  return (
    <Page title="Achados" lead="O que não bateu entre o extrato e o livro, e o que foi feito a respeito.">
      <Loaded state={state}>
        {({ runs, sources }) => {
          if (runs.length === 0) {
            return (
              <Empty title="Nenhum achado ainda" action={<LinkButton kind="solid" href={href('fontes')}>Escolher uma fonte</LinkButton>}>
                Os achados aparecem depois da primeira conciliação.
              </Empty>
            )
          }
          const current = runs.find((r) => r.run_id === runId) || runs[0]
          const name = (run) => sources.find((s) => s.source_id === run.source_id)?.name || 'Fonte'
          return (
            <>
              <div className="picker"><Field label="Conciliação">
                <select value={current.run_id} onChange={(e) => go('achados', e.target.value)}>
                  {runs.map((r) => <option key={r.run_id} value={r.run_id}>{name(r)}, {moment(r.created_at)}</option>)}
                </select>
              </Field></div>
              <Results key={current.run_id} run={current} />
            </>
          )
        }}
      </Loaded>
    </Page>
  )
}

// Results opens on the cases. The findings one by one stay a step away, for deciding many
// of one kind at once, and are all there is for a run from before cases were kept.
function Results({ run }) {
  const [view, setView] = useState('cases')
  const state = useLoad(() => recon.caseSummary(run.run_id), [run.run_id, view])
  return (
    <Loaded state={state}>
      {(summary) => !hasCases(summary) ? <List run={run} /> : (
        <>
          <Money summary={summary} />
          <Section>
            <Choice label="Ver por" value={view} onChange={setView} options={[['cases', 'Casos'], ['findings', 'Achado por achado']]} />
            <p className="note">
              {view === 'cases'
                ? 'Um caso junta tudo o que o mesmo erro deixou no extrato e no livro. Uma decisão fecha o caso inteiro.'
                : 'Cada linha que não bateu, uma a uma. Aqui dá para decidir várias do mesmo tipo de uma vez.'}
            </p>
            {view === 'cases' && <Cases run={run} summary={summary} onChange={state.reload} />}
          </Section>
          {view === 'findings' && <List run={run} onChange={state.reload} />}
        </>
      )}
    </Loaded>
  )
}

function List({ run, onChange }) {
  const runId = run.run_id
  const { canWrite } = useSession()
  const [status, setStatus] = useState('open')
  const [kind, setKind] = useState('')
  const [pages, setPages] = useState(1)
  const [selected, setSelected] = useState(() => new Set())
  const state = useLoad(async () => {
    const batches = await Promise.all(
      Array.from({ length: pages }, (_, i) => recon.findings(runId, { status, kind, limit: PAGE, offset: i * PAGE })))
    return { findings: batches.flat(), more: batches.at(-1).length === PAGE }
  }, [runId, status, kind, pages])
  // An answer may arrive after the filter changed: reload what is on screen by then.
  const reload = useRef(state.reload)
  reload.current = state.reload
  const [done, setDone] = useState(0)
  const [decided, setDecided] = useState(null)
  // Only to name the lines. The findings stand without it.
  const records = useLoad(() => loadRecords(run), [run])
  // A selection belongs to the filter it was made in: nobody decides what they cannot see.
  const filter = (set) => (value) => { set(value); setPages(1); setSelected(new Set()); setDecided(null) }
  const choosing = canWrite && status === 'open'

  return (
    <Section>
      <Choice label="Situação" value={status} onChange={filter(setStatus)} options={[['open', 'Abertos'], ['resolved', 'Resolvidos'], ['ignored', 'Dispensados']]} />
      <div className="picker"><Field label="Tipo">
        <select value={kind} onChange={(e) => filter(setKind)(e.target.value)}>
          <option value="">Todos os tipos</option>
          {Object.entries(findingKinds).map(([key, { name }]) => <option key={key} value={key}>{name}</option>)}
        </select>
      </Field></div>
      {choosing && (
        <Bulk
          key={kind} runId={runId} kind={kind} selected={selected} onSelect={setSelected}
          onDone={(answer) => { setDecided(outcome(answer)); setPages(1); reload.current(); onChange?.() }}
          available={state.data?.findings.length > 0}
        />
      )}
      {decided && <Notice title={decided.title}>{decided.left && <p>{decided.left}</p>}</Notice>}
      <p className="visually-hidden" role="status">{done > 0 ? `${plural(done, 'achado resolvido', 'achados resolvidos')} agora.` : ''}</p>
      {state.loading ? <Loading label="Carregando os achados" /> : state.error ? <Failure error={state.error} onRetry={state.retry} /> : (
        <>
          {state.data.findings.length === 0 ? (
            status === 'open' && !kind ? (
              <Empty title="Nada em aberto" action={<LinkButton kind="solid" href={href('conciliacoes', runId)}>Ir para o fechamento</LinkButton>}>
                Tudo desta conciliação foi decidido. O próximo passo é assinar o fechamento.
              </Empty>
            ) : <p className="note">{kind ? 'Nenhum achado deste tipo nesta situação.' : 'Nenhum achado nesta situação.'}</p>
          ) : (
            <ul className="findings">
              {state.data.findings.map((f) => (
                <Finding
                  key={f.exception_id} finding={f} record={records.data?.get(f.record_id)}
                  selected={selected.has(f.exception_id)} onSelect={choosing ? () => setSelected((old) => toggle(old, f.exception_id)) : null}
                  onDone={() => {
                    setDone(done + 1)
                    setSelected((old) => (old.has(f.exception_id) ? toggle(old, f.exception_id) : old))
                    reload.current()
                    onChange?.()
                  }}
                />
              ))}
            </ul>
          )}
          {state.data.more && <Button onClick={() => setPages(pages + 1)}>Mostrar mais achados</Button>}
        </>
      )}
    </Section>
  )
}

function Finding({ finding, record, selected, onSelect, onDone }) {
  const { canWrite } = useSession()
  const [resolving, setResolving] = useState(false)
  const kind = findingKinds[finding.kind] || { name: finding.kind, next: '' }
  const isOpen = finding.status === 'open'
  return (
    <li className={`finding ${isOpen ? 'open' : 'decided'}`}>
      <div className="finding-head">
        <h3>
          {onSelect ? <label className="check"><input type="checkbox" checked={selected} onChange={onSelect} /> {kind.name}</label> : kind.name}
        </h3>
        <p className="finding-amount">{money(finding.amount, finding.currency)}</p>
      </div>
      <p>{findingExplanation(finding, record)}</p>
      {finding.ledger_entries?.length > 0 && <p className="finding-entry">No livro: {finding.ledger_entries.map(entryLabel).join('; ')}</p>}
      {isOpen && <p className="note">{kind.next}</p>}
      <p className="finding-meta">{severities[finding.severity] || finding.severity}, de {day(finding.occurred_at)}</p>
      {finding.status !== 'open' && (
        <Decision status={finding.status} resolution={finding.resolution} by={finding.resolved_by} at={moment(finding.resolved_at)} />
      )}
      {isOpen && canWrite && (resolving
        ? <Resolve onCancel={() => setResolving(false)} onDecide={async (status, note) => { await recon.resolve(finding.exception_id, status, note); onDone() }} />
        : <Button onClick={() => setResolving(true)}>Resolver</Button>)}
    </li>
  )
}
