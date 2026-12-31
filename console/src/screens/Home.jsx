import { billing, recon } from '../api.js'
import { hasCases } from '../cases.js'
import { day, localDate, money, moment, number, plural } from '../format.js'
import { BUY } from '../intent.js'
import { daysLeft } from '../plans.js'
import { go, href } from '../router.js'
import { SAMPLE_NAME, SAMPLE_PERIOD, loadSample } from '../sample.js'
import { useSession } from '../session.jsx'
import { kinds } from '../texts.js'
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
    own: { ingests: own(ingests), runs: own(runs), closes: own(closes), usesLedger: sources.some((s) => s.config?.balance_id), resolvedOne: resolved.some(Boolean) },
    hasSample: samples.length > 0,
  }
}

const greeting = (hour) => (hour < 5 || hour >= 18 ? 'Boa noite' : hour < 12 ? 'Bom dia' : 'Boa tarde')
const today = new Intl.DateTimeFormat('pt-BR', { weekday: 'long', day: 'numeric', month: 'long' })

export function Home() {
  const session = useSession()
  const state = useLoad(loadHome, [])
  const now = new Date()
  const first = (session.user.name || '').split(' ')[0]
  const usesLedger = session.deployment.candidate_source === 'ledger'
  return (
    <Page
      title={`${greeting(now.getHours())}${first ? `, ${first}` : ''}`}
      lead={today.format(now).replace(/^./, (c) => c.toUpperCase())}
    >
      {session.deployment.billing_enabled && session.can('billing:read') && session.user.owner_id !== 'default' && <PlanLine />}
      <Loaded state={state} rows={5}>
        {(data) => (
          <>
            {session.canWrite && !usesLedger && <Doors quiet={data.latest.length > 0} />}
            {data.sources.length > 0 && <Accounts data={data} />}
            <FirstSteps own={data.own} hasSample={data.hasSample} />
            {data.close && <LastClose close={data.close} sources={data.sources} />}
            <Explore />
          </>
        )}
      </Loaded>
    </Page>
  )
}

// PlanLine says how much of the plan is used and, during the trial, how long it lasts.
function PlanLine() {
  const { can } = useSession()
  const state = useLoad(async () => ({ ...(await billing.subscription()), billed: await billing.invoices().catch(() => null) }), [])
  const ent = state.data?.entitlement
  if (!ent) return null // Not worth an error on the first screen. "Plano e uso" shows it.
  const trial = ent.status === 'trialing'
  const days = trial ? daysLeft(ent.trial_ends_at) : 0
  const unlimited = ent.included_lines < 0
  const pix = state.data.billed?.invoices.find((i) => i.status === 'open')
  return (
    <div className="plan-line">
      <p>
        <b>{trial ? `Teste do ${ent.plan_name}: ${days === 1 ? 'último dia' : `faltam ${days} dias`}` : `Plano ${ent.plan_name}`}</b>
        <span>{unlimited ? plural(ent.used_lines, 'linha neste mês', 'linhas neste mês') : `${number(ent.used_lines)} de ${number(ent.included_lines)} linhas neste mês`}</span>
      </p>
      {pix?.claimed_at
        ? <p>Pix em conferência</p>
        : can('billing:write') && (pix
          ? <LinkButton href={href(BUY, 'pagamento')}>Pagar por Pix</LinkButton>
          : ['trialing', 'free', 'expired'].includes(ent.status) && <LinkButton href={href(BUY)}>Ver planos</LinkButton>)}
    </div>
  )
}

// Doors are the two ways in, on the two papers: files on one, a provider on the other.
function Doors({ quiet }) {
  return (
    <div className={`papers doors${quiet ? ' quiet' : ''}`}>
      <a className="paper bank" href={href(CHECK)}>
        <h2>Conferir dois arquivos</h2>
        <p>O extrato do banco e a planilha de vendas. O resultado sai na hora.</p>
      </a>
      <a className="paper sales" href={href('fontes', null, { nova: 'conexao' })}>
        <h2>Conectar meio de pagamento</h2>
        <p>Asaas, Mercado Pago, Stripe, Pagar.me ou AbacatePay. O Tract busca todo dia.</p>
      </a>
    </div>
  )
}

// Accounts are the sources, each with how its last reconciliation stands.
function Accounts({ data: { sources, latest } }) {
  const { canWrite } = useSession()
  return (
    <Section title="Suas contas" action={canWrite && <LinkButton href={href('fontes', null, { nova: '1' })}>Nova conta</LinkButton>}>
      <ul className="rows">
        {sources.slice(0, SOURCES_SHOWN).map((source) => {
          const last = latest.find(({ run }) => run.source_id === source.source_id)
          return (
            <li key={source.source_id} className="row-link">
              <a href={last ? href('conciliacoes', last.run.run_id) : href('fontes', source.source_id)}>
                <span className="row-title">{source.name}</span>
                <span className="row-sub">{last ? `Conferida em ${moment(last.run.finished_at || last.run.created_at)}` : kinds[source.kind] || source.kind}</span>
              </a>
              {last ? <Balance run={last.run} open={last.summary.open} /> : <span />}
              <p className="row-end">{last ? <Standing {...last} /> : 'Ainda não conferida'}</p>
            </li>
          )
        })}
      </ul>
      {sources.length > SOURCES_SHOWN && <p><a href={href('fontes')}>Ver as {sources.length} contas</a></p>}
    </Section>
  )
}

function Standing({ run, summary, cases }) {
  if (summary.open === 0) return 'Nada em aberto'
  return <a className="flagged" href={href('achados', run.run_id)}>{hasCases(cases) ? plural(cases.open, 'caso aberto', 'casos abertos') : plural(summary.open, 'achado aberto', 'achados abertos')}</a>
}

// Explore is what else there is, for who can use it.
function Explore() {
  const { can, isOwner, canWrite } = useSession()
  const more = [
    canWrite && ['Conferir as tarifas do contrato', 'Diga quanto foi combinado com o meio de pagamento, e o Tract mostra cada cobrança acima disso.', href('fontes')],
    isOwner && ['Trazer a equipe', 'O financeiro confere e assina. O contador só consulta.', href('usuarios')],
    can('api-keys:write') && ['Ligar ao seu sistema', 'Uma chave de API envia as vendas sozinha e lê os resultados.', href('chaves')],
    isOwner && ['Ver quem fez o quê', 'Cada decisão fica registrada com nome, dia e hora.', href('atividade')],
  ].filter(Boolean)
  if (!more.length) return null
  return (
    <Section title="O que mais dá para fazer">
      <ul className="explore">
        {more.map(([name, text, to]) => <li key={name}><a href={to}><h3>{name}</h3><p>{text}</p></a></li>)}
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
        done: bookWasImported() || own.usesLedger || own.runs.some((r) => r.candidate_count > 0),
        name: 'Traga as suas vendas', text: 'A planilha do seu sistema, ou o que você já registra no livro próprio.',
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
