import { recon } from '../api.js'
import { hasCases } from '../cases.js'
import { day, localDate, money, moment, plural } from '../format.js'
import { go, href } from '../router.js'
import { SAMPLE_NAME, SAMPLE_PERIOD, loadSample } from '../sample.js'
import { useSession } from '../session.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { BookWarning } from '../ui/Shell.jsx'
import { Button, Failure, LinkButton, Loaded, Page, Section } from '../ui/parts.jsx'
import { Balance } from '../ui/Balance.jsx'
import { bookWasImported } from './Book.jsx'
import { CHECK } from './Check.jsx'

const SOURCES_SHOWN = 6

async function loadHome() {
  const [sources, ingests, runs, closes] = await Promise.all([
    recon.sources(), recon.ingests({ status: 'completed' }), recon.runs(), recon.closes(),
  ])
  // The latest pass of each source is the one that says how things stand.
  const latest = []
  for (const run of runs) {
    if (run.status === 'completed' && !latest.some((r) => r.source_id === run.source_id)) latest.push(run)
  }
  const shown = latest.slice(0, SOURCES_SHOWN)
  // The steps are about somebody's own data, so the sample does not tick them.
  const samples = sources.filter((s) => s.name === SAMPLE_NAME).map((s) => s.source_id)
  const own = (list) => list.filter((item) => !samples.includes(item.source_id))
  const [summaries, cases, resolved] = await Promise.all([
    Promise.all(shown.map((run) => recon.findingSummary(run.run_id))),
    Promise.all(shown.map((run) => recon.caseSummary(run.run_id))),
    own(closes).length
      ? [true]
      : Promise.all(own(shown).map(async (run) => (await recon.findings(run.run_id, { status: 'resolved', limit: 1 })).length > 0)),
  ])
  return {
    sources,
    close: closes[0],
    latest: shown.map((run, i) => ({ run, summary: summaries[i], cases: cases[i], source: sources.find((s) => s.source_id === run.source_id) })),
    own: { ingests: own(ingests), runs: own(runs), closes: own(closes), resolvedOne: resolved.some(Boolean) },
    hasSample: samples.length > 0,
  }
}

export function Home() {
  const session = useSession()
  const state = useLoad(loadHome, [])
  const first = (session.user.name || '').split(' ')[0]
  return (
    <Page
      title={first ? `Olá, ${first}` : 'Início'} lead="O que precisa de atenção na conciliação."
      action={state.data?.latest.length > 0 && session.canWrite && session.deployment.candidate_source !== 'ledger' && <LinkButton kind="solid" href={href(CHECK)}>Conferir um período</LinkButton>}
    >
      <Loaded state={state} rows={5}>
        {(data) => (
          <>
            {data.latest.length > 0 && <Attention latest={data.latest} />}
            <FirstSteps own={data.own} hasSample={data.hasSample} />
            {data.close && <LastClose close={data.close} sources={data.sources} />}
          </>
        )}
      </Loaded>
    </Page>
  )
}

function Attention({ latest }) {
  return (
    <Section title="Última conciliação de cada fonte">
      <ul className="rows">
        {latest.map(({ run, summary, cases, source }) => (
          <li key={run.run_id} className="row-link">
            <a href={href('conciliacoes', run.run_id)}>
              <span className="row-title">{source?.name || 'Fonte'}</span>
              <span className="row-sub">{moment(run.finished_at || run.created_at)}</span>
            </a>
            <Balance run={run} open={summary.open} />
            <p className="row-end">
              {summary.open > 0
                ? <a className="flagged" href={href('achados', run.run_id)}>{hasCases(cases) ? plural(cases.open, 'caso aberto', 'casos abertos') : plural(summary.open, 'achado aberto', 'achados abertos')}</a>
                : 'Nada em aberto'}
            </p>
          </li>
        ))}
      </ul>
    </Section>
  )
}

function FirstSteps({ own, hasSample }) {
  const { deployment, canWrite } = useSession()
  const usesLedger = deployment.candidate_source === 'ledger'
  const sample = useAction(async () => {
    const run = await loadSample()
    go('conciliacoes', run.run_id)
  })

  const steps = [
    {
      done: own.ingests.some((i) => i.record_count > 0),
      name: 'Traga um extrato', text: 'Suba o arquivo do banco e a planilha de vendas na mesma tela, ou conecte o provedor de pagamento.',
      link: href(usesLedger ? 'fontes' : CHECK), action: usesLedger ? 'Criar fonte' : 'Conferir um período',
    },
    usesLedger
      ? { done: true, name: 'O livro é o ledger do Tract', text: 'Os extratos são comparados com as transações registradas neste servidor.' }
      : {
        done: bookWasImported() || own.runs.some((r) => r.candidate_count > 0),
        name: 'Traga as suas vendas', text: 'O que você registrou no seu sistema, para comparar com o extrato.',
        link: href(CHECK), action: 'Enviar vendas',
      },
    {
      done: own.runs.some((r) => r.status === 'completed'),
      name: 'Rode a conciliação', text: 'O Tract liga cada linha do extrato a um lançamento e explica por quê.',
      link: href('fontes'), action: 'Escolher fonte',
    },
    {
      done: own.resolvedOne,
      name: 'Resolva um achado', text: 'Diga o que foi feito com cada diferença. Fica registrado com o seu nome.',
      link: href('achados'), action: 'Ver achados',
    },
    {
      done: own.closes.length > 0,
      name: 'Assine o primeiro fechamento', text: 'Um retrato do período, que não muda depois de assinado.',
      link: href('conciliacoes'), action: 'Ver conciliações',
    },
  ]
  const next = steps.findIndex((s) => !s.done)
  if (next < 0) return null

  return (
    <Section title="Primeiros passos" note={`${steps.filter((s) => s.done).length} de ${steps.length} feitos com os seus dados`}>
      <BookWarning />
      <ol className="steps">
        {steps.map((step, i) => (
          <li key={step.name} className={step.done ? 'done' : i === next ? 'next' : ''}>
            <span className="step-state">{step.done ? 'Feito' : i === next ? 'Agora' : 'Depois'}</span>
            <div>
              <h3>{step.name}</h3>
              <p>{step.text}</p>
            </div>
            {!step.done && i === next && canWrite && <LinkButton href={step.link} kind="solid">{step.action}</LinkButton>}
          </li>
        ))}
      </ol>
      {canWrite && !hasSample && (
        <div className="sample">
          <div>
            <h3>Quer ver antes de usar os seus dados?</h3>
            <p>
              {usesLedger
                ? 'O exemplo precisa do livro importado, que este servidor não usa hoje.'
                : `O exemplo cria uma fonte com sete linhas de ${SAMPLE_PERIOD} e já roda a conciliação. A data antiga evita que se misturem aos seus lançamentos.`}
              {deployment.billing_enabled && !usesLedger && ' As sete linhas contam no uso do mês.'}
            </p>
          </div>
          <Button busy={sample.busy} busyLabel="Preparando…" disabled={usesLedger} onClick={sample.run}>Usar dados de exemplo</Button>
          <Failure error={sample.error} />
        </div>
      )}
      {!canWrite && <p className="note">Seu papel é só de leitura. Um dono ou alguém do financeiro faz estes passos.</p>}
    </Section>
  )
}

function LastClose({ close, sources }) {
  const source = sources.find((s) => s.source_id === close.source_id)
  return (
    <Section title="Último fechamento">
      <ul className="rows">
        <li className="row-link">
          <a href={href('fechamentos')}>
            <span className="row-title">{source?.name || 'Fonte'}, {day(close.period_start)} a {day(close.period_end)}</span>
            <span className="row-sub">Assinado por {close.closed_by} em {localDate(close.closed_at)}</span>
          </a>
          <p className="row-end">
            {close.balanced ? 'Sem diferença' : <span className="flagged">Restou {money(close.residual, close.currency)}</span>}
          </p>
        </li>
      </ul>
    </Section>
  )
}
