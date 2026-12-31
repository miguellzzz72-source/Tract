import { useEffect, useState } from 'react'
import { billing } from '../api.js'
import { cents, lastDay, number, plural } from '../format.js'
import { useSession } from '../session.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { Button, Choice, Denied, Empty, Failure, Loaded, Notice, Page, Section } from '../ui/parts.jsx'
import { Charges, Payer, Receipts } from './Charges.jsx'

const statuses = { free: 'Gratuito', trialing: 'Teste grátis', active: 'Ativo', grace: 'Em carência', expired: 'Vencido' }

export function Plan() {
  const { can, deployment } = useSession()
  if (!can('billing:read')) return <Page title="Plano e uso"><Denied what="O plano é visível para donos e para o financeiro." /></Page>
  if (!deployment.billing_enabled) {
    return <Page title="Plano e uso"><Empty title="Sem cobrança neste servidor">Não há limite de linhas nem plano para escolher.</Empty></Page>
  }
  return <Loader />
}

function Loader() {
  const state = useLoad(async () => {
    // The charges go first, because reading them issues the next one and the plan follows.
    // Without them the rest of the page still opens.
    const billed = await billing.invoices().catch((error) => ({ error }))
    return { ...(await billing.subscription()), billed }
  }, [])
  // Coming back from the bank is when there is news.
  const { reload } = state
  useEffect(() => {
    window.addEventListener('focus', reload)
    return () => window.removeEventListener('focus', reload)
  }, [reload])
  return (
    <Page title="Plano e uso">
      <Loaded state={state}>{(data) => <Details data={data} onChange={state.reload} />}</Loaded>
    </Page>
  )
}

function Details({ data, onChange }) {
  const { can } = useSession()
  const { entitlement: ent, subscription, usage, billed } = data
  const unlimited = ent.included_lines < 0
  const share = unlimited || !ent.included_lines ? 0 : Math.min(1, ent.used_lines / ent.included_lines)
  const manage = can('billing:write')
  const ends = Boolean(subscription?.cancel_at_period_end)
  const trial = useAction(async () => { await billing.trial(); onChange() })
  const license = useAction(async () => save(await billing.license(), ent.owner_id))

  return (
    <>
      <Section title={`Plano ${ent.plan_name || ent.plan_id}`} note={dates(ent, ends)}>
        <div className="usage">
          <p className="usage-figure">
            {number(ent.used_lines)} <span>{unlimited ? 'linhas neste mês, sem limite' : `de ${number(ent.included_lines)} linhas neste mês`}</span>
          </p>
          {!unlimited && (
            <div className="meter" role="meter" aria-label="Uso do mês" aria-valuemin={0} aria-valuemax={ent.included_lines} aria-valuenow={Math.min(ent.used_lines, ent.included_lines)}>
              <i style={{ width: `${share * 100}%` }} />
            </div>
          )}
          {ent.overage_lines > 0 && <p>{plural(ent.overage_lines, 'linha excedente', 'linhas excedentes')}, cerca de {cents(ent.estimated_overage_cents)}.</p>}
        </div>
        {ent.blocked
          ? <Notice title="O limite do mês acabou"><p>Novos extratos e conciliações voltam no próximo mês, ou agora com um plano maior. O que já existe continua disponível.</p></Notice>
          : share >= 0.8 && !ent.overage_allowed && <Notice title={`${Math.floor(share * 100)}% do limite usado`}><p>Ao chegar a 100%, novos extratos ficam bloqueados até o próximo mês.</p></Notice>}
        {manage ? (
          <div className="actions">
            {ent.can_start_trial && !billed.recurrence && <Button kind="solid" busy={trial.busy} onClick={trial.run}>Testar o Pro por {ent.trial_days} dias</Button>}
            {['trialing', 'active', 'grace'].includes(ent.status) && data.license_public_key && <Button busy={license.busy} onClick={license.run}>Baixar licença</Button>}
            {/^https:\/\//.test(subscription?.manage_url || '') && <a className="button outline" href={subscription.manage_url} target="_blank" rel="noopener noreferrer">Gerenciar assinatura</a>}
          </div>
        ) : <p className="note">Só donos da conta mudam o plano.</p>}
        <Failure error={trial.error || license.error} />
      </Section>
      {data.confirms_payments && <Receipts plans={data.plans} canConfirm={manage} onChange={onChange} />}
      {data.sells_by_pix && <Charges billed={billed} plans={data.plans} canPay={manage} onChange={onChange} />}
      <Plans plans={data.plans} current={ent} canBuy={manage && (data.sells_by_pix || data.providers?.length > 0)} asksPayer={data.sells_by_pix} renews={billed.recurrence} ends={ends} onChange={onChange} />
      {usage.history.length > 1 && (
        <Section title="Meses anteriores">
          <dl className="facts">
            {usage.history.map((u) => <div key={u.period}><dt>{u.period.split('-').reverse().join('/')}</dt><dd>{plural(u.lines, 'linha', 'linhas')}</dd></div>)}
          </dl>
        </Section>
      )}
    </>
  )
}

function dates(ent, ends) {
  const parts = [statuses[ent.status] || ent.status]
  if (ent.status === 'trialing' && ent.trial_ends_at) parts.push(`até ${lastDay(ent.trial_ends_at)}`)
  else if (ent.current_period_end) parts.push(`até ${lastDay(ent.current_period_end)}`)
  return `${parts.join(' ')}${ends && ent.status === 'active' ? ', sem renovação' : ''}.`
}

function save({ license }, owner) {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob([`${license}\n`], { type: 'text/plain' }))
  link.download = `licenca-tract-${owner || 'conta'}.txt`
  link.click()
  URL.revokeObjectURL(link.href)
}

function Plans({ plans, current, canBuy, asksPayer, renews, ends, onChange }) {
  const [interval, setPeriod] = useState('monthly')
  const [chosen, setChosen] = useState(null)
  // What was paid, or the trial, is used up first.
  const starts = ['trialing', 'active'].includes(current.status) ? current.trial_ends_at || current.current_period_end : ''
  const buy = useAction(async (planId) => {
    const { checkout_url: url } = await billing.checkout(planId, interval)
    if (/^https:\/\//.test(url || '')) window.location.assign(url)
  })
  return (
    <Section title="Planos">
      <Choice label="Cobrança" value={interval} onChange={setPeriod} options={[['monthly', 'Mensal'], ['yearly', 'Anual']]} />
      <ul className="rows">
        {plans.map((p) => {
          const price = interval === 'monthly' ? p.monthly_price_cents : p.yearly_price_cents
          return (
            <li key={p.id} className="row">
              <div>
                <span className="row-title">{p.name}{p.id === current.plan_id && ' (atual)'}</span>
                <span className="row-sub">
                  {p.unlimited || p.included_lines < 0 ? 'Linhas sem limite' : `${number(p.included_lines)} linhas por mês`}
                  {p.overage_per_line_cents > 0 && `, ${cents(p.overage_per_line_cents)} por linha a mais`}
                </span>
              </div>
              <div className="row-end">
                <p>{p.contact_sales ? 'Sob consulta' : price > 0 ? `${cents(price)} por ${interval === 'monthly' ? 'mês' : 'ano'}` : 'Grátis'}</p>
                {canBuy && p.self_serve && price > 0 && (renews ? p.id !== renews.plan_id || interval !== renews.interval : p.id !== current.plan_id || current.status !== 'active' || ends) && <Button busy={buy.busy} onClick={() => (asksPayer ? setChosen(p.id) : buy.run(p.id))}>Assinar</Button>}
              </div>
              {chosen === p.id && <Payer plan={p} interval={interval} price={price} starts={starts} onDone={() => { setChosen(null); onChange() }} onCancel={() => setChosen(null)} />}
            </li>
          )
        })}
      </ul>
      <Failure error={buy.error} />
    </Section>
  )
}
