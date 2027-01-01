import { useState } from 'react'
import { recon } from '../api.js'
import { hasCases } from '../cases.js'
import { moment, plural } from '../format.js'
import { loadRecords } from '../records.js'
import { go, href } from '../router.js'
import { useSession } from '../session.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { Balance } from '../ui/Balance.jsx'
import { Money } from '../ui/Cases.jsx'
import { FeeCheck } from '../ui/FeeCheck.jsx'
import { Pair } from '../ui/Pair.jsx'
import { Button, Choice, Confirm, Failure, Field, LinkButton, Loaded, Loading, Notice, Page, Section } from '../ui/parts.jsx'

const PAGE = 100

export function RunDetail({ id }) {
  const state = useLoad(async () => {
    const run = await recon.run(id)
    const [source, summary, cases, closes, records] = await Promise.all([
      recon.source(run.source_id),
      recon.findingSummary(id),
      recon.caseSummary(id),
      recon.closes({ source_id: run.source_id }),
      loadRecords(run),
    ])
    return { run, source, summary, cases, records, close: closes.find((c) => c.run_id === id) }
  }, [id])

  if (state.loading || state.error) return <Page title="Conciliação"><Loaded state={state} rows={6}>{() => null}</Loaded></Page>
  const { run, source, summary, cases, records, close } = state.data

  if (run.status !== 'completed') {
    return (
      <Page title={source.name} lead={`Conciliação de ${moment(run.created_at)}`}>
        <Notice title={run.status === 'failed' ? 'Esta conciliação falhou' : 'Ainda em andamento'}>
          {run.error && <details><summary>Detalhe técnico</summary><p className="code" lang="en">{run.error}</p></details>}
          {run.status === 'failed'
            ? <LinkButton href={href('fontes', source.source_id)}>Voltar à fonte e tentar de novo</LinkButton>
            : <Button onClick={state.reload}>Atualizar</Button>}
        </Notice>
      </Page>
    )
  }

  return (
    <Page title={source.name} lead={`Conciliação de ${moment(run.finished_at || run.created_at)}`}>
      <Balance run={run} legend />
      <Money summary={cases} action={<LinkButton kind="solid" href={href('achados', id)}>Ver os casos</LinkButton>} />
      {!hasCases(cases) && summary.open > 0 && (
        <Notice tone="flag" title={plural(summary.open, 'achado aberto', 'achados abertos')}>
          <p>{severityLine(summary.by_severity)}</p>
          <LinkButton kind="solid" href={href('achados', id)}>Resolver achados</LinkButton>
        </Notice>
      )}
      <FeeCheck run={run} />
      <Pairs run={run} source={source} records={records} locked={Boolean(close)} onReview={state.reload} />
      <Close run={run} source={source} summary={summary} cases={cases} close={close} />
    </Page>
  )
}

function severityLine({ high, medium, low }) {
  const parts = [
    high > 0 && plural(high, 'grave', 'graves'),
    medium > 0 && plural(medium, 'média', 'médias'),
    low > 0 && plural(low, 'leve', 'leves'),
  ].filter(Boolean)
  return `Por gravidade: ${parts.join(', ')}.`
}

function Pairs({ run, source, records, locked, onReview }) {
  const { canWrite } = useSession()
  const [filter, setFilter] = useState('')
  const [pages, setPages] = useState(1)
  const state = useLoad(async () => {
    const batches = await Promise.all(
      Array.from({ length: pages }, (_, i) => recon.pairs(run.run_id, { status: filter, limit: PAGE, offset: i * PAGE })))
    return { pairs: batches.flat(), more: batches.at(-1).length === PAGE }
  }, [run.run_id, filter, pages])
  const options = [['', 'Todos'], ['review', 'A revisar'], ['ambiguous', 'Ambíguos'], ['matched', 'Conciliados'], ['unmatched', 'Sem par'], ['confirmed', 'Confirmados'], ['rejected', 'Rejeitados']]
  const reviewed = () => { state.reload(); onReview() }

  return (
    <Section title="Pares" note="O banco no claro, as suas vendas e lançamentos no escuro. Abra um par para ver por que foram ligados.">
      <Choice label="Mostrar" value={filter} onChange={(v) => { setFilter(v); setPages(1) }} options={options} />
      {state.loading ? <Loading label="Carregando os pares" /> : state.error ? <Failure error={state.error} onRetry={state.retry} /> : (
        <>
          {state.data.pairs.length === 0
            ? <p className="note">{filter ? 'Nenhum par nesta situação.' : 'Nenhuma linha encontrou par no livro. Os achados dizem o que fazer com cada uma.'}</p>
            : (
              <ul className="pairs">
                {state.data.pairs.map((p) => (
                  <Pair key={p.pair_id} pair={p} record={records.get(p.record_id)} currency={source.currency} canReview={canWrite && !locked} onReview={reviewed} />
                ))}
              </ul>
            )}
          {state.data.more && <Button onClick={() => setPages(pages + 1)}>Mostrar mais pares</Button>}
        </>
      )}
    </Section>
  )
}

function Close({ run, source, summary, cases, close }) {
  const { user, canWrite } = useSession()
  const [note, setNote] = useState('')
  const pending = useLoad(async () => {
    const [review, ambiguous] = await Promise.all(['review', 'ambiguous'].map((status) => recon.pairs(run.run_id, { status, limit: PAGE })))
    return review.length + ambiguous.length
  }, [run, summary.open])
  const sign = useAction(async () => {
    const signed = await recon.close(run.run_id, note.trim())
    go('fechamentos', signed.close_id)
  })

  if (close) {
    return (
      <Section split title="Fechamento">
        <p>Assinado por {close.closed_by} em {moment(close.closed_at)}. O retrato não muda mais.</p>
        <LinkButton href={href('fechamentos', close.close_id)}>Ver fechamento</LinkButton>
      </Section>
    )
  }
  const { high } = summary.by_severity
  const blocked = [
    high > 0 && (hasCases(cases) ? 'os casos graves abertos' : plural(high, 'achado grave aberto', 'achados graves abertos')),
    pending.data > 0 && plural(pending.data, 'par a revisar', 'pares a revisar'),
  ].filter(Boolean)

  return (
    <Section split title="Fechar o período">
      {!canWrite ? <p className="note">Seu papel é só de leitura. Alguém do financeiro assina o fechamento.</p>
        : pending.loading ? <Loading rows={1} />
          : blocked.length > 0 ? (
            <p>Ainda não dá para assinar. Falta decidir {blocked.join(' e ')}.</p>
          ) : (
            <div className="form">
              <p>
                O fechamento guarda os totais de {source.name} como estão agora, assinados por {user.name || user.email}.
                Depois de assinado, não pode ser alterado nem apagado.
              </p>
              <Field label="Observação" hint={summary.open > 0 ? 'Há achados em aberto. Explique por que fechar assim.' : 'Obrigatória quando sobra diferença entre extrato e livro.'}>
                <textarea rows={3} maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)} />
              </Field>
              <Failure error={sign.error} />
              <Confirm kind="solid" label="Assinar fechamento" question="Assinar? Não dá para desfazer." confirmLabel="Assinar" busy={sign.busy} onConfirm={sign.run} />
            </div>
          )}
    </Section>
  )
}
