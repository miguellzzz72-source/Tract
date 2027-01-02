import { notices, recon } from '../api.js'
import { hasCases } from '../cases.js'
import { day, localDate, money, moment, number, plural } from '../format.js'
import { found, remembered } from '../notices.js'
import { bank, sales } from '../proof.js'
import { go, href } from '../router.js'
import { SAMPLE_NAME, SAMPLE_PERIOD, loadSample } from '../sample.js'
import { useSession } from '../session.jsx'
import { standing } from '../standing.js'
import { kinds } from '../texts.js'
import { useAction, useLoad } from '../ui/hooks.js'
import { Icon } from '../ui/Icon.jsx'
import { BookWarning } from '../ui/Shell.jsx'
import { Button, Failure, LinkButton, Loaded, Page, Section } from '../ui/parts.jsx'
import { Balance } from '../ui/Balance.jsx'
import { bookWasImported } from './Book.jsx'
import { CHECK } from './Check.jsx'
import { DAILY } from './Daily.jsx'

const SOURCES_SHOWN = 6
// How many older statements are looked at for what was left open in them.
const OLDER_READ = 18

async function loadHome() {
  const [sources, ingests, runs, closes, now] = await Promise.all([
    recon.sources(), recon.ingests({ status: 'completed' }), recon.runs({ limit: 200 }), recon.closes(),
    // One figure of the screen. Without it the others still say how things are.
    notices.today().catch(() => null),
  ])
  // The latest pass of each source is the one that says how things stand.
  const latest = []
  const older = []
  for (const run of standing(runs)) (latest.some((r) => r.source_id === run.source_id) ? older : latest).push(run)
  const shown = latest.slice(0, SOURCES_SHOWN)
  // The steps are about somebody's own data, so the sample does not tick them.
  const samples = sources.filter((s) => s.name === SAMPLE_NAME).map((s) => s.source_id)
  const own = (list) => list.filter((item) => !samples.includes(item.source_id))
  const [before, summaries, cases, resolved] = await Promise.all([
    Promise.all(older.slice(0, OLDER_READ).map(async (run) => ({ run, open: await openIn(run) }))),
    Promise.all(shown.map((run) => recon.findingSummary(run.run_id))),
    Promise.all(shown.map((run) => recon.caseSummary(run.run_id))),
    own(closes).length
      ? [true]
      : Promise.all(own(shown).map(async (run) => (await recon.findings(run.run_id, { status: 'resolved', limit: 1 })).length > 0)),
  ])
  return {
    sources,
    close: closes[0],
    found: now && found(now.today, { money, date: localDate }),
    before: before.filter(({ open }) => open > 0),
    latest: shown.map((run, i) => ({ run, summary: summaries[i], cases: cases[i], source: sources.find((s) => s.source_id === run.source_id) })),
    own: { ingests: own(ingests), runs: own(runs), closes: own(closes), usesLedger: sources.some((s) => s.config?.balance_id), resolvedOne: resolved.some(Boolean) },
    hasSample: samples.length > 0,
  }
}

// openIn counts what a run still has to decide. One from before cases were kept has findings only.
async function openIn({ run_id: id }) {
  const cases = await recon.caseSummary(id)
  return hasCases(cases) ? cases.open : (await recon.findingSummary(id)).open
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
      <Loaded state={state} rows={5}>
        {(data) => (
          <>
            {data.latest.length > 0 && <Figures data={data} />}
            <div className="columns">
              <div>
                {session.canWrite && !usesLedger && data.latest.length === 0 && <Doors />}
                {data.sources.length > 0 && <Accounts data={data} />}
                <FirstSteps own={data.own} />
                {data.close && <LastClose close={data.close} sources={data.sources} />}
              </div>
              <div>
                {data.latest.length > 0 && !remembered() && <Morning />}
                {session.canWrite && !data.hasSample && <Sample />}
                <Explore />
              </div>
            </div>
          </>
        )}
      </Loaded>
    </Page>
  )
}

// Figures is how things stand today, on one line: what is open, what was checked, how much
// of the statements found its pair and when the last period was signed.
function Figures({ data: { sources, latest, before, close, found: total } }) {
  const open = latest.reduce((n, { summary, cases }) => n + (hasCases(cases) ? cases.open : summary.open), 0)
    + before.reduce((n, one) => n + one.open, 0)
  // The list opens on the newest one, so it opens where there is something when only an older has it.
  const where = latest.find(({ summary }) => summary.open > 0)?.run.run_id || before[0]?.run.run_id
  const lines = latest.reduce((n, { run }) => n + run.record_count, 0)
  const matched = latest.reduce((n, { run }) => n + run.matched, 0)
  const figures = [
    ['Em aberto', open > 0 ? <span className="flagged">{number(open)}</span> : 'Nada', open > 0 ? 'para decidir' : 'tudo decidido', href('achados', where)],
    ['Linhas com par', lines ? `${Math.floor((matched / lines) * 100)}%` : '0%', `${number(matched)} de ${number(lines)}`, href('conciliacoes')],
    total
      ? ['Encontrado fora do lugar', total.amount, total.text, href('achados')]
      : ['Contas conferidas', number(latest.length), `de ${number(sources.length)}`, href('fontes')],
    ['Último fechamento', close ? localDate(close.closed_at) : 'Nenhum', close ? `por ${close.closed_by}` : 'assine quando fechar o mês', href('fechamentos')],
  ]
  return (
    <ul className="figures">
      {figures.map(([name, value, text, to]) => <li key={name}><a href={to}><span>{name}</span><b>{value}</b><small>{text}</small></a></li>)}
    </ul>
  )
}

// Morning offers the notice of the day, until this browser takes it.
const Morning = () => (
  <Section title="O resumo do dia no seu celular">
    <p>Às 8h você sabe se tudo bateu, sem abrir nada. Só chega quando houver novidade.</p>
    <div className="actions"><LinkButton href={href(DAILY)}>Ver como fica</LinkButton></div>
  </Section>
)

// Doors are the two ways in, on the two papers: files on one, a provider on the other. The
// lines on them are the drawing of the sign-in page, cut short.
function Doors() {
  return (
    <div className="papers doors">
      <a className="paper bank" href={href(CHECK)}>
        <Lines rows={bank.slice(3, 7)} />
        <div>
          <h2>Conferir dois arquivos</h2>
          <p>O extrato do banco e a planilha de vendas. O resultado sai na hora.</p>
        </div>
      </a>
      <a className="paper sales" href={href('fontes', null, { nova: 'conexao' })}>
        <Lines rows={[...sales.slice(3, 5), null, sales.at(-1)]} />
        <div>
          <h2>Conectar meio de pagamento</h2>
          <p>Asaas, Mercado Pago, Stripe, Pagar.me ou AbacatePay. O Tract busca todo dia.</p>
        </div>
      </a>
    </div>
  )
}

const Lines = ({ rows }) => (
  <span className="door-lines" aria-hidden="true">
    {rows.map((row, i) => <span key={i} className={row?.[2] ? 'odd' : ''}>{row && <><span>{row[0]}</span><b>{row[1]}</b></>}</span>)}
  </span>
)

// Accounts are the sources, each with how its last reconciliation stands.
function Accounts({ data: { sources, latest, before } }) {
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
              <div className="row-end">{last ? <Standing {...last} before={before.filter(({ run }) => run.source_id === source.source_id)} /> : 'Ainda não conferida'}</div>
            </li>
          )
        })}
      </ul>
      {sources.length > SOURCES_SHOWN && <p><a href={href('fontes')}>Ver as {sources.length} contas</a></p>}
    </Section>
  )
}

function Standing({ run, summary, cases, before }) {
  const left = before.reduce((n, { open }) => n + open, 0)
  return (
    <>
      {summary.open > 0
        ? <a className="flagged" href={href('achados', run.run_id)}>{hasCases(cases) ? plural(cases.open, 'caso aberto', 'casos abertos') : plural(summary.open, 'achado aberto', 'achados abertos')}</a>
        : left === 0 && 'Nada em aberto'}
      {left > 0 && <a className="flagged" href={href('achados', before[0].run.run_id)}>{left} em {before.length === 1 ? 'extrato anterior' : 'extratos anteriores'}</a>}
    </>
  )
}

// Explore is what else there is, for who can use it.
function Explore() {
  const { can, isOwner, canWrite } = useSession()
  const more = [
    canWrite && ['pagamentos', 'Conferir as tarifas do contrato', 'Diga quanto foi combinado com o meio de pagamento, e o Tract mostra cada cobrança acima disso.', href('fontes')],
    ['assistentes', 'Perguntar ao Claude ou ao ChatGPT', 'Ligue um deles à conta e pergunte o que não bateu este mês.', href('assistentes')],
    isOwner && ['usuarios', 'Trazer a equipe', 'O financeiro confere e assina. O contador só consulta.', href('usuarios')],
    can('api-keys:write') && ['chaves', 'Ligar ao seu sistema', 'Uma chave de API envia as vendas sozinha e lê os resultados.', href('chaves')],
    isOwner && ['atividade', 'Ver quem fez o quê', 'Cada decisão fica registrada com nome, dia e hora.', href('atividade')],
  ].filter(Boolean)
  return (
    <Section title="O que mais dá para fazer">
      <ul className="explore">
        {more.map(([icon, name, text, to]) => <li key={name}><a href={to}><Icon name={icon} /><div><h3>{name}</h3><p>{text}</p></div></a></li>)}
      </ul>
    </Section>
  )
}

function FirstSteps({ own }) {
  const { deployment, canWrite } = useSession()
  const usesLedger = deployment.candidate_source === 'ledger'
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
            <span className="step-state">{step.done ? <Icon name="feito" /> : i + 1}<span className="visually-hidden">{step.done ? 'Feito' : i === next ? 'Agora' : 'Depois'}</span></span>
            <div>
              <h3>{step.name}</h3>
              <p>{step.text}</p>
            </div>
            {!step.done && i === next && canWrite && <LinkButton href={step.link} kind="solid">{step.action}</LinkButton>}
          </li>
        ))}
      </ol>
      {!canWrite && <p className="note">Seu papel é só de leitura. Um dono ou alguém do financeiro faz estes passos.</p>}
    </Section>
  )
}

// Sample is for who wants to see a result before bringing anything.
function Sample() {
  const { deployment } = useSession()
  const usesLedger = deployment.candidate_source === 'ledger'
  const sample = useAction(async () => {
    const run = await loadSample()
    go('conciliacoes', run.run_id)
  })
  return (
    <Section title="Quer ver antes de usar os seus dados?">
      <p className="note">
        {usesLedger
          ? 'O exemplo precisa do livro importado, que este servidor não usa hoje.'
          : `O exemplo cria uma fonte com sete linhas de ${SAMPLE_PERIOD} e já roda a conciliação. A data antiga evita que se misturem aos seus lançamentos.`}
        {deployment.billing_enabled && !usesLedger && ' As sete linhas contam no uso do mês.'}
      </p>
      <Button busy={sample.busy} busyLabel="Preparando…" disabled={usesLedger} onClick={sample.run}>Usar dados de exemplo</Button>
      <Failure error={sample.error} />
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
