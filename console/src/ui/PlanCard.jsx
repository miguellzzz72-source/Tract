import { cents, number, plural } from '../format.js'
import { BUY } from '../intent.js'
import { daysLeft } from '../plans.js'
import { href } from '../router.js'
import { useSession } from '../session.jsx'

// PlanCard says how much of the plan is used, how long the trial lasts and what to do about it.
export function PlanCard({ plan }) {
  const { can } = useSession()
  const ent = plan?.entitlement
  if (!ent) return null // Not worth an error in the menu. "Plano e uso" shows it.
  const trial = ent.status === 'trialing'
  const days = trial ? daysLeft(ent.trial_ends_at) : 0
  const unlimited = ent.included_lines < 0
  const share = unlimited || !ent.included_lines ? 0 : Math.min(1, ent.used_lines / ent.included_lines)
  const pix = plan.billed?.invoices.find((i) => i.status === 'open')
  const offer = can('billing:write') && (pix
    ? [pix.kind === 'lines' ? href('plano') : href(BUY, 'pagamento'), 'Pagar por Pix']
    : ['trialing', 'free', 'expired'].includes(ent.status) && [href(BUY), 'Ver planos'])
  return (
    <div className="plan-card">
      <p className="plan-card-name">
        <a href={href('plano')}>{trial ? `Teste do ${ent.plan_name}` : `Plano ${ent.plan_name}`}</a>
        {trial && <span>{days === 1 ? 'último dia' : `${days} dias`}</span>}
      </p>
      {!unlimited && <div className="meter" aria-hidden="true"><i style={{ width: `${share * 100}%` }} /></div>}
      <p>{unlimited ? plural(ent.used_lines, 'linha neste mês', 'linhas neste mês') : `${number(ent.used_lines)} de ${number(ent.included_lines)} linhas`}</p>
      {ent.overage_lines > 0 && <p>A mais: {cents(ent.estimated_overage_cents)}</p>}
      {pix?.claimed_at ? <p className="plan-card-state">Pix em conferência</p> : offer && <a className="button" href={offer[0]}>{offer[1]}</a>}
    </div>
  )
}
