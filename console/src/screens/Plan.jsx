import { useEffect, useState } from 'react'
import { billing } from '../api.js'
import { cents, lastDay, number, plural } from '../format.js'
import { BUY, toParams } from '../intent.js'
import { href } from '../router.js'
import { cheaper, included, intervals } from '../plans.js'
import { useSession } from '../session.jsx'
import { planChanged, useAction, useLoad } from '../ui/hooks.js'
import { Button, Choice, Denied, Empty, Failure, LinkButton, Loaded, Notice, Page, Section } from '../ui/parts.jsx'
import { Charges, Receipts } from './Charges.jsx'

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
  const bigger = cheaper(data.plans, ent)
  const ends = Boolean(subscription?.cancel_at_period_end)
  const trial = useAction(async () => { await billing.trial(); planChanged(); onChange() })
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
          {ent.overage_lines > 0 && (
            <p>
              {plural(ent.overage_lines, 'linha', 'linhas')} acima do plano até agora: {cents(ent.estimated_overage_cents)}.
              {ent.estimated_overage_cents >= 1000 ? ` A cobrança chega no começo de ${nextMonth()}, com 10 dias para pagar.` : ' Menos de R$ 10,00 fica para somar com o mês seguinte.'}
              {bigger && ` No ${bigger.name}, sairia por menos.`}
            </p>
          )}
        </div>
        {ent.block_reason === 'lines_unpaid' ? (
          <Notice title="O plano parou no limite do mês">
            <p>Há uma cobrança de linhas a mais vencida. Pague abaixo, e novos extratos voltam assim que o Pix for confirmado.</p>
          </Notice>
        ) : ent.blocked
          ? <Notice title="O limite do mês acabou"><p>Novos extratos e conciliações voltam no próximo mês, ou agora com um plano maior. O que já existe continua disponível.</p></Notice>
          : share >= 0.8 && ent.overage_lines === 0 && (ent.overage_allowed ? (
            <Notice title={`${Math.floor(share * 100)}% do limite usado`}>
              <p>O Tract não para em 100%. Cada linha a mais custa {cents(ent.overage_per_line_cents)}, cobrada no mês que vem.</p>
            </Notice>
          ) : <Notice title={`${Math.floor(share * 100)}% do limite usado`}><p>Ao chegar a 100%, novos extratos ficam bloqueados até o próximo mês.</p></Notice>)}
        {manage ? (
          <div className="actions">
            {ent.can_start_trial && !billed.recurrence && <Button kind="solid" busy={trial.busy} onClick={trial.run}>Testar o Pro por {ent.trial_days} dias</Button>}
            {ent.limits.license && ['trialing', 'active', 'grace'].includes(ent.status) && data.license_public_key && <Button busy={license.busy} onClick={license.run}>Baixar licença</Button>}
            {/^https:\/\//.test(subscription?.manage_url || '') && <a className="button outline" href={subscription.manage_url} target="_blank" rel="noopener noreferrer">Gerenciar assinatura</a>}
          </div>
        ) : <p className="note">Só donos da conta mudam o plano.</p>}
        <Failure error={trial.error || license.error} />
      </Section>
      {data.confirms_payments && <Receipts plans={data.plans} canConfirm={manage} onChange={onChange} />}
      {data.sells_by_pix && <Charges billed={billed} plans={data.plans} canPay={manage} onChange={onChange} />}
      <Plans plans={data.plans} current={ent} canBuy={manage} renews={billed.recurrence} ends={ends} />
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

const month = new Intl.DateTimeFormat('pt-BR', { month: 'long', timeZone: 'UTC' })
const nextMonth = (now = new Date()) => month.format(new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 1)))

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

function Plans({ plans, current, canBuy, renews, ends }) {
  const [interval, setPeriod] = useState('monthly')
  return (
    <Section title="Planos">
      <Choice label="Cobrança" value={interval} onChange={setPeriod} options={intervals} />
      <ul className="rows">
        {plans.map((p) => {
          const price = interval === 'monthly' ? p.monthly_price_cents : p.yearly_price_cents
          return (
            <li key={p.id} className="row">
              <div>
                <span className="row-title">{p.name}{p.id === current.plan_id && ' (atual)'}</span>
                <span className="row-sub">{included(p).map((group) => group.items[0]).slice(0, 2).join('. ')}.</span>
              </div>
              <div className="row-end">
                <p>{p.contact_sales ? 'Sob consulta' : price > 0 ? `${cents(price)} por ${interval === 'monthly' ? 'mês' : 'ano'}` : 'Grátis'}</p>
                {canBuy && p.self_serve && price > 0 && (renews ? p.id !== renews.plan_id || interval !== renews.interval : p.id !== current.plan_id || current.status !== 'active' || ends)
                  && <LinkButton href={href(BUY, null, toParams({ plan: p.id, interval }))}>Ver e assinar</LinkButton>}
              </div>
            </li>
          )
        })}
      </ul>
    </Section>
  )
}
