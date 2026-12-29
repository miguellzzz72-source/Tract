import { recon } from '../api.js'
import { day, isZero, moment, money, plural } from '../format.js'
import { href } from '../router.js'
import { useLoad } from '../ui/hooks.js'
import { Empty, LinkButton, Loaded, Page, Section } from '../ui/parts.jsx'

export function Closes({ id }) {
  const state = useLoad(async () => {
    const [closes, sources] = await Promise.all([recon.closes({ limit: 100 }), recon.sources()])
    return { closes, sources }
  }, [])
  return (
    <Page title="Fechamentos" lead="Períodos assinados. Um fechamento é um retrato: não muda depois.">
      <Loaded state={state}>
        {({ closes, sources }) => closes.length === 0 ? (
          <Empty title="Nenhum fechamento assinado" action={<LinkButton kind="solid" href={href('conciliacoes')}>Ver conciliações</LinkButton>}>
            Quando uma conciliação não tem mais nada grave em aberto, você assina o fechamento na tela dela.
          </Empty>
        ) : (
          <Section>
            <ul className="closes">
              {closes.map((c) => (
                <Close key={c.close_id} close={c} open={c.close_id === id} source={sources.find((s) => s.source_id === c.source_id)} />
              ))}
            </ul>
          </Section>
        )}
      </Loaded>
    </Page>
  )
}

function Close({ close, source, open }) {
  const total = (value) => money(value, close.currency)
  const period = close.period_start === close.period_end ? day(close.period_start) : `${day(close.period_start)} a ${day(close.period_end)}`
  return (
    <li>
      <details className="close" open={open || undefined}>
        <summary>
          <span>
            <span className="row-title">{source?.name || 'Fonte'}, {period}</span>
            <span className="row-sub">Assinado por {close.closed_by} em {moment(close.closed_at)}</span>
          </span>
          <span className="row-end">{close.balanced ? 'Sem diferença' : <span className="flagged">Restou {total(close.residual)}</span>}</span>
        </summary>
        <div className="close-body">
          <dl className="sums">
            <div><dt>Total do extrato</dt><dd>{total(close.statement_total)}</dd></div>
            <div><dt>Total do livro nos pares</dt><dd>{total(close.ledger_total)}</dd></div>
            {!isZero(close.adjustment_total) && <div><dt>Ajustes aprovados</dt><dd>{total(close.adjustment_total)}</dd></div>}
            <div className={close.balanced ? 'sum' : 'sum odd'}><dt>Diferença restante</dt><dd>{total(close.residual)}</dd></div>
          </dl>
          <p>
            {plural(close.matched, 'par', 'pares')}, {close.auto_matched} sem precisar de revisão.{' '}
            {plural(close.exceptions_total, 'achado', 'achados')}, {close.exceptions_open} em aberto na assinatura.
          </p>
          {close.note && <p className="quote">{close.note}</p>}
          <p className="note">Autenticado por <code>{close.closed_by_key || 'chave mestra'}</code></p>
          <LinkButton href={href('conciliacoes', close.run_id)}>Ver a conciliação</LinkButton>
        </div>
      </details>
    </li>
  )
}
