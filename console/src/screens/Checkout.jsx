import { useEffect, useState } from 'react'
import { billing } from '../api.js'
import { cents, lastDay } from '../format.js'
import { BUY, forget, fromParams, toParams } from '../intent.js'
import { bill, included, intervals, sellable } from '../plans.js'
import { go, href } from '../router.js'
import { useSession } from '../session.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { Brand } from '../ui/Mark.jsx'
import { Button, Choice, Empty, Failure, Field, LinkButton, Loaded, Notice } from '../ui/parts.jsx'
import { Pay } from './Charges.jsx'
import { CompanyForm } from './Company.jsx'

const steps = [
  ['empresa', 'Sua empresa', 'Para quem é a cobrança'],
  ['plano', 'Seu plano', 'O que você leva e quanto custa'],
  ['pagamento', 'Pagamento', 'Um Pix, sem cartão'],
]

const load = async () => {
  const [account, company, billed] = await Promise.all([billing.subscription(), billing.profile(), billing.invoices()])
  return { ...account, company, billed }
}

// Checkout is the way from choosing a plan to paying for it. It has the page to itself.
export function Checkout({ id, params }) {
  const { can, deployment } = useSession()
  useEffect(() => {
    document.title = 'Assinar · Tract'
    forget() // It got here. Coming back later must not start it again.
  }, [])
  return (
    <div className="checkout">
      <header>
        <a href="#/" aria-label="Tract, início"><Brand /></a>
        <a href="#/">Voltar ao aplicativo</a>
      </header>
      {!deployment.billing_enabled
        ? <main><Empty title="Este servidor não cobra">Não há plano para assinar nem limite de linhas.</Empty></main>
        : !can('billing:write')
          ? <main><Empty title="Só donos da conta assinam">Peça a um dono da conta para escolher o plano.</Empty></main>
          : <Steps id={id} params={params} />}
    </div>
  )
}

function Steps({ id, params }) {
  const state = useLoad(load, [])
  // Coming back from the bank is when there is news.
  const { reload } = state
  useEffect(() => {
    window.addEventListener('focus', reload)
    return () => window.removeEventListener('focus', reload)
  }, [reload])
  return (
    <Loaded state={state} rows={6}>
      {(data) => <Buying data={data} step={id} choice={fromParams(params)} reload={state.reload} />}
    </Loaded>
  )
}

function Buying({ data, step: asked, choice, reload }) {
  const { user } = useSession()
  const [company, setCompany] = useState(data.company)
  const [extras, setExtras] = useState(data.billed.recurrence?.extras || { users: 0, connections: 0 })
  const [email, setEmail] = useState(data.billed.recurrence?.payer.email || user.email)
  const open = data.billed.invoices.find((i) => i.status === 'open')
  const first = !company.complete ? 'empresa' : 'plano'
  const paid = data.billed.recurrence && !open && data.entitlement.status === 'active'
  const step = asked === 'pagamento' && (open || paid) ? asked : asked === 'empresa' || !company.complete ? 'empresa' : asked === 'plano' ? asked : first
  const at = steps.findIndex(([key]) => key === step)
  const plan = data.plans.find((p) => p.id === choice.plan)
  const visit = (next, picked = choice) => go(BUY, next, toParams(picked))
  const sells = data.sells_by_pix || data.providers.length > 0

  const buy = useAction(async () => {
    const { checkout_url: url } = await billing.checkout(plan.id, choice.interval, sellable(plan, extras), { name: company.profile.company, email })
    if (/^https:\/\//.test(url || '')) return window.location.assign(url)
    visit('pagamento')
    reload()
  })

  useEffect(() => {
    window.scrollTo(0, 0)
    document.querySelector('.checkout main')?.scrollTo(0, 0)
  }, [step])

  return (
    <>
      <nav aria-label="Etapas">
        <ol className="stages">
          {steps.map(([key, name, text], i) => {
            const reachable = i < at && step !== 'pagamento'
            const body = <><b>{name}</b><span>{text}</span></>
            return (
              <li key={key} className={i < at ? 'done' : ''} aria-current={i === at ? 'step' : undefined}>
                {reachable ? <a href={href(BUY, key, toParams(choice))}>{body}</a> : <div>{body}</div>}
              </li>
            )
          })}
        </ol>
      </nav>
      <main className={step}>
        {step === 'empresa' && (
          <>
            <section>
              <h1>Conte quem é a empresa</h1>
              <p className="lead">Usamos estes dados na cobrança e para falar com você. Leva um minuto.</p>
              <CompanyForm profile={company.profile} label="Continuar" onSaved={(next) => { setCompany(next); visit('plano') }} />
            </section>
            <Receipt plan={plan} interval={choice.interval} extras={sellable(plan, extras)} data={data} />
          </>
        )}
        {step === 'plano' && (
          <>
            <section>
              <h1>Escolha o plano</h1>
              <p className="lead">Os dois fazem a mesma conferência. Mudam o volume, a equipe e o que se liga ao seu sistema.</p>
              {!sells && <Notice title="O pagamento ainda não abriu"><p>O Tract está em fase de teste. Você pode montar o plano e ver o preço, e nada será cobrado.</p></Notice>}
              <Choice label="Cobrança" value={choice.interval} onChange={(interval) => visit('plano', { ...choice, interval })} options={intervals} />
              <Offers plans={data.plans} current={data.entitlement} choice={choice} onPick={(id) => visit('plano', { ...choice, plan: id })} />
            </section>
            <Receipt plan={plan} interval={choice.interval} extras={sellable(plan, extras)} onExtras={setExtras} company={company.profile.company} data={data}>
              {sells
                ? (
                  <form onSubmit={(e) => { e.preventDefault(); buy.run() }}>
                    <Field label="E-mail para as cobranças">
                      <input type="email" name="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)} />
                    </Field>
                    <Failure error={buy.error} />
                    <Button type="submit" kind="solid" busy={buy.busy} busyLabel="Gerando…">{data.sells_by_pix ? 'Gerar o Pix' : 'Ir para o pagamento'}</Button>
                  </form>
                )
                : <LinkButton kind="solid" href="#/">Continuar no teste grátis</LinkButton>}
            </Receipt>
          </>
        )}
        {step === 'pagamento' && !open && (
          <section>
            <h1>O plano {data.entitlement.plan_name} está ativo</h1>
            <p className="lead">Vale até {lastDay(data.entitlement.current_period_end)}. A próxima cobrança aparece dez dias antes.</p>
            <div className="actions"><LinkButton kind="solid" href="#/">Ir para o início</LinkButton></div>
          </section>
        )}
        {step === 'pagamento' && open && <Payment open={open} data={data} onChange={reload} back={() => visit('plano')} />}
      </main>
    </>
  )
}

// Offers are the plans one under the other, and then what the picked one includes.
function Offers({ plans, current, choice, onPick }) {
  const active = ['active', 'grace'].includes(current.status) ? current.plan_id : ''
  const picked = plans.find((p) => p.id === choice.plan)
  return (
    <>
      <div className="offers" role="radiogroup" aria-label="Plano">
        {plans.filter((p) => p.self_serve && p.monthly_price_cents > 0).map((p) => (
          <label key={p.id} className="offer">
            <input type="radio" name="plan" checked={p === picked} onChange={() => onPick(p.id)} />
            <span className="offer-name">{p.name}{p.id === active && <small>Seu plano hoje</small>}</span>
            <span className="offer-text">{p.description}</span>
            <span className="offer-price">
              <b>{cents(choice.interval === 'yearly' ? Math.round(p.yearly_price_cents / 12) : p.monthly_price_cents).replace(/,00$/, '')}</b> por mês
            </span>
          </label>
        ))}
      </div>
      <section key={picked.id} className="offer-includes" aria-label={`O que vem no ${picked.name}`}>
        <h2>O que vem no {picked.name}</h2>
        {included(picked).map((group) => (
          <div key={group.title}>
            <h3>{group.title}</h3>
            <ul>{group.items.map((item) => <li key={item}>{item}</li>)}</ul>
          </div>
        ))}
      </section>
    </>
  )
}

function Stepper({ name, price, value, onChange }) {
  return (
    <div className="stepper" role="group" aria-label={name}>
      <div>
        <span>{name}</span>
        <small>{cents(price).replace(/,00$/, '')} cada, por mês</small>
      </div>
      <button type="button" aria-label="Tirar um" disabled={value === 0} onClick={() => onChange(value - 1)}>−</button>
      <output aria-live="polite">{value}</output>
      <button type="button" aria-label="Pôr mais um" disabled={value >= 100} onClick={() => onChange(value + 1)}>+</button>
    </div>
  )
}

// Receipt is the white paper: what will be charged, line by line, and when.
function Receipt({ plan, interval, extras, onExtras, company, data, children }) {
  const { lines, total } = bill(plan, interval, extras)
  const { trial_ends_at: trial, current_period_end: paid, status } = data.entitlement
  const starts = ['trialing', 'active'].includes(status) ? trial || paid : ''
  const period = interval === 'yearly' ? 'ano' : 'mês'
  return (
    <aside className="bill" aria-label="Resumo do pedido">
      <h2>{company || 'O seu pedido'}</h2>
      {onExtras && (plan.extra_user_cents > 0 || plan.extra_connection_cents > 0) && (
        <div className="bill-extras">
          {plan.extra_user_cents > 0 && <Stepper name="Pessoas a mais" price={plan.extra_user_cents} value={extras.users} onChange={(users) => onExtras({ ...extras, users })} />}
          {plan.extra_connection_cents > 0 && <Stepper name="Conexões a mais" price={plan.extra_connection_cents} value={extras.connections} onChange={(connections) => onExtras({ ...extras, connections })} />}
        </div>
      )}
      <dl>
        {lines.map((l) => <div key={l.name}><dt>{l.name}{l.count > 1 && `, ${l.count}`}</dt><dd>{cents(l.cents)}</dd></div>)}
        <div className="bill-total"><dt>Total por {period}</dt><dd>{cents(total)}</dd></div>
      </dl>
      {(data.sells_by_pix || data.providers.length > 0) && (
        <p>
          {starts
            ? `O primeiro Pix vence em ${lastDay(starts)}, quando termina o que você já tem. Pagar antes não perde nenhum dia.`
            : 'O plano começa quando o pagamento for confirmado.'}
          {' '}Nada é cobrado sozinho.
        </p>
      )}
      {children}
    </aside>
  )
}

function Payment({ open, data, onChange, back }) {
  const { recurrence } = data.billed
  const plan = data.plans.find((p) => p.id === recurrence.plan_id)
  return (
    <section>
      <h1>{open.claimed_at ? 'Estamos conferindo o seu Pix' : `Pague ${cents(recurrence.amount_cents)} por Pix`}</h1>
      {open.claimed_at
        ? (
          <>
            <p className="lead">Assim que ele aparecer no banco, o plano {plan.name} é liberado. Você não precisa ficar nesta página.</p>
            <div className="actions"><LinkButton kind="solid" href="#/">Ir para o início</LinkButton></div>
          </>
        )
        : (
          <>
            <Pay invoice={open} amount={recurrence.amount_cents} plan={plan.name} onChange={onChange} />
            <p className="note">Quer pagar depois? A cobrança fica guardada em <a href={href('plano')}>Plano e uso</a>. <button type="button" className="text" onClick={back}>Mudar o plano</button></p>
          </>
        )}
    </section>
  )
}
