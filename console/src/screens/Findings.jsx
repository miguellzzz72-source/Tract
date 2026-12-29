import { useRef, useState } from 'react'
import { entryLabel } from '../entries.js'
import { recon } from '../api.js'
import { day, moment, money, plural } from '../format.js'
import { loadRecords } from '../records.js'
import { go, href } from '../router.js'
import { useSession } from '../session.jsx'
import { outcome, toggle } from '../selection.js'
import { findingExplanation, findingKinds, severities } from '../texts.js'
import { Bulk } from '../ui/Bulk.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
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
              <List key={current.run_id} run={current} />
            </>
          )
        }}
      </Loaded>
    </Page>
  )
}

function List({ run }) {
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
          onDone={(answer) => { setDecided(outcome(answer)); setPages(1); reload.current() }}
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
        <p className="finding-decision">
          {finding.resolution}
          <span>{finding.status === 'ignored' ? 'Dispensado' : 'Resolvido'} por {finding.resolved_by} em {moment(finding.resolved_at)}</span>
        </p>
      )}
      {isOpen && canWrite && (resolving
        ? <Resolve finding={finding} onDone={onDone} onCancel={() => setResolving(false)} />
        : <Button onClick={() => setResolving(true)}>Resolver</Button>)}
    </li>
  )
}

function Resolve({ finding, onDone, onCancel }) {
  const { user } = useSession()
  const [text, setText] = useState('')
  const [missing, setMissing] = useState(false)
  const resolve = useAction(async (status) => {
    await recon.resolve(finding.exception_id, status, text.trim())
    onDone()
  })
  const decide = (status) => {
    setMissing(!text.trim())
    if (text.trim()) resolve.run(status)
  }
  return (
    <form className="form" onSubmit={(e) => { e.preventDefault(); decide('resolved') }}>
      <Field label="O que foi feito?" hint={`Fica registrado com o nome de ${user.name || user.email} e não pode ser editado.`} error={missing && 'Escreva o que foi feito. Só marcar como resolvido não conta a história.'}>
        <textarea autoFocus rows={2} maxLength={2000} value={text} onChange={(e) => { setText(e.target.value); setMissing(false) }} />
      </Field>
      <Failure error={resolve.error} />
      <div className="actions">
        <Button type="submit" kind="solid" busy={resolve.busy} busyLabel="Registrando…">Marcar como resolvido</Button>
        <Button disabled={resolve.busy} onClick={() => decide('ignored')}>Dispensar</Button>
        <Button kind="quiet" onClick={onCancel}>Cancelar</Button>
      </div>
      <p className="note">Dispensar é para o que não pede ação, como uma diferença já conhecida.</p>
    </form>
  )
}
