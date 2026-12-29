import { useState } from 'react'
import { recon } from '../api.js'
import { day, moment, money, plural } from '../format.js'
import { loadRecords } from '../records.js'
import { go, href } from '../router.js'
import { useSession } from '../session.jsx'
import { findingExplanation, findingKinds, severities } from '../texts.js'
import { useAction, useLoad } from '../ui/hooks.js'
import { Button, Choice, Empty, Failure, Field, LinkButton, Loaded, Loading, Page, Section } from '../ui/parts.jsx'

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
  const [status, setStatus] = useState('open')
  const [pages, setPages] = useState(1)
  const state = useLoad(async () => {
    const batches = await Promise.all(
      Array.from({ length: pages }, (_, i) => recon.findings(runId, { status, limit: PAGE, offset: i * PAGE })))
    return { findings: batches.flat(), more: batches.at(-1).length === PAGE }
  }, [runId, status, pages])
  const [done, setDone] = useState(0)
  // Only to name the lines. The findings stand without it.
  const records = useLoad(() => loadRecords(run), [run])

  return (
    <Section>
      <Choice label="Situação" value={status} onChange={(v) => { setStatus(v); setPages(1) }} options={[['open', 'Abertos'], ['resolved', 'Resolvidos'], ['ignored', 'Dispensados']]} />
      <p className="visually-hidden" role="status">{done > 0 ? `${plural(done, 'achado resolvido', 'achados resolvidos')} agora.` : ''}</p>
      {state.loading ? <Loading label="Carregando os achados" /> : state.error ? <Failure error={state.error} onRetry={state.retry} /> : (
        <>
          {state.data.findings.length === 0 ? (
            status === 'open' ? (
              <Empty title="Nada em aberto" action={<LinkButton kind="solid" href={href('conciliacoes', runId)}>Ir para o fechamento</LinkButton>}>
                Tudo desta conciliação foi decidido. O próximo passo é assinar o fechamento.
              </Empty>
            ) : <p className="note">Nenhum achado nesta situação.</p>
          ) : (
            <ul className="findings">
              {state.data.findings.map((f) => <Finding key={f.exception_id} finding={f} record={records.data?.get(f.record_id)} onDone={() => { setDone(done + 1); state.reload() }} />)}
            </ul>
          )}
          {state.data.more && <Button onClick={() => setPages(pages + 1)}>Mostrar mais achados</Button>}
        </>
      )}
    </Section>
  )
}

function Finding({ finding, record, onDone }) {
  const { canWrite } = useSession()
  const [resolving, setResolving] = useState(false)
  const kind = findingKinds[finding.kind] || { name: finding.kind, next: '' }
  const isOpen = finding.status === 'open'
  return (
    <li className={`finding ${isOpen ? 'open' : 'decided'}`}>
      <div className="finding-head">
        <h3>{kind.name}</h3>
        <p className="finding-amount">{money(finding.amount, finding.currency)}</p>
      </div>
      <p>{findingExplanation(finding, record)}</p>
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
