import { recon } from '../api.js'
import { moment, plural } from '../format.js'
import { href } from '../router.js'
import { useLoad } from '../ui/hooks.js'
import { Balance } from '../ui/Balance.jsx'
import { Empty, LinkButton, Loaded, Page, Section } from '../ui/parts.jsx'

export function Runs() {
  const state = useLoad(async () => {
    const [runs, sources] = await Promise.all([recon.runs(), recon.sources()])
    return { runs, sources }
  }, [])
  return (
    <Page title="Conciliações" lead="Cada vez que um extrato foi comparado com o livro.">
      <Loaded state={state}>
        {({ runs, sources }) => runs.length === 0 ? (
          <Empty title="Nenhuma conciliação ainda" action={<LinkButton kind="solid" href={href('fontes')}>Escolher uma fonte</LinkButton>}>
            Abra uma fonte que já tenha extrato e rode a primeira comparação.
          </Empty>
        ) : <Section><RunList runs={runs} sources={sources} /></Section>}
      </Loaded>
    </Page>
  )
}

export function RunList({ runs, sources }) {
  return (
    <ul className="rows">
      {runs.map((run) => {
        const source = sources?.find((s) => s.source_id === run.source_id)
        return (
          <li key={run.run_id} className="row-link">
            <a href={href('conciliacoes', run.run_id)}>
              <span className="row-title">{sources ? source?.name || 'Fonte' : moment(run.created_at)}</span>
              {sources && <span className="row-sub">{moment(run.created_at)}</span>}
            </a>
            {run.status === 'completed' ? <Balance run={run} /> : <span />}
            <p className="row-end">
              {run.status === 'completed' ? outcome(run) : run.status === 'failed' ? 'Falhou' : 'Em andamento'}
            </p>
          </li>
        )
      })}
    </ul>
  )
}

function outcome(run) {
  if (run.unmatched > 0) return <span className="flagged">{plural(run.unmatched, 'linha sem par', 'linhas sem par')}</span>
  const pending = run.review + run.ambiguous
  return pending > 0 ? plural(pending, 'par a revisar', 'pares a revisar') : 'Tudo com par'
}
