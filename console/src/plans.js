// What a plan costs and what it includes, in words. The numbers are the server's.

import { cents, number, plural } from './format.js'

const YEARLY_MONTHS = 10 // A year costs ten months. See billing/limits.go.

export const intervals = [['monthly', 'Mensal'], ['yearly', 'Anual, 2 meses grátis']]

const periods = (interval) => (interval === 'yearly' ? YEARLY_MONTHS : 1)

// bill lists what one period costs, line by line, and what it adds up to.
export function bill(plan, interval, extras) {
  const line = (name, count, price) => ({ name, count, cents: count * price * periods(interval) })
  const lines = [
    { name: `Plano ${plan.name}`, count: 1, cents: interval === 'yearly' ? plan.yearly_price_cents : plan.monthly_price_cents },
    line('Pessoas a mais', plan.extra_user_cents > 0 ? extras.users : 0, plan.extra_user_cents),
    line('Conexões a mais', plan.extra_connection_cents > 0 ? extras.connections : 0, plan.extra_connection_cents),
  ].filter((l) => l.count > 0)
  return { lines, total: lines.reduce((sum, l) => sum + l.cents, 0) }
}

// sellable drops the extras that a plan does not have, when somebody goes from one to another.
export const sellable = (plan, extras) => ({
  users: plan.extra_user_cents > 0 ? extras.users : 0,
  connections: plan.extra_connection_cents > 0 ? extras.connections : 0,
})

const upTo = (n, one, many, none) => (n < 0 ? none : plural(n, one, many))

function history(days) {
  if (days < 0) return 'Atividade guardada sem prazo, para auditoria'
  if (days >= 730) return `Atividade dos últimos ${Math.round(days / 365)} anos, para auditoria`
  return days >= 365 ? 'Atividade do último ano, para auditoria' : `Atividade dos últimos ${days} dias`
}

// included groups what comes with a plan by what somebody does with it.
export function included(plan) {
  const l = plan.limits
  return [
    { title: 'Conferir', items: [
      plan.unlimited ? 'Linhas de extrato sem limite' : `${number(plan.included_lines)} linhas de extrato por mês`,
      plan.overage_per_line_cents > 0 && `Não para no limite: ${cents(plan.overage_per_line_cents)} por linha a mais`,
      upTo(l.connections, 'meio de pagamento conectado', 'meios de pagamento conectados', 'Meios de pagamento conectados sem limite'),
      'Tarifas do contrato conferidas uma a uma',
      'Fechamento assinado, que não muda depois',
    ] },
    { title: 'Trabalhar em equipe', items: [
      upTo(l.users, 'pessoa na conta', 'pessoas na conta', 'Pessoas sem limite'),
      'Papéis de dono, financeiro e leitura',
      l.company_login && 'Login da empresa: Google, Microsoft, Okta',
      history(l.activity_days),
    ] },
    { title: 'Ligar ao seu sistema', items: [
      'API completa, com chaves separadas por permissão',
      l.transactions < 0 ? 'Livro próprio, sem limite de transações' : `Livro próprio, com até ${number(l.transactions)} transações`,
      l.license && 'Licença para rodar nos seus servidores',
    ] },
  ].map((group) => ({ ...group, items: group.items.filter(Boolean) }))
}

// daysLeft counts the days until something ends, today included.
export const daysLeft = (end, now = Date.now()) => Math.max(0, Math.ceil((new Date(end).getTime() - now) / 86400000))

// cheaper is a plan that would cost less this month than the one they have with its lines over it.
export function cheaper(plans, ent) {
  const mine = plans.find((p) => p.id === ent.plan_id)
  if (!mine || !(ent.overage_lines > 0)) return undefined
  return plans.find((p) => p.self_serve && p.monthly_price_cents > mine.monthly_price_cents
    && p.included_lines >= ent.used_lines && p.monthly_price_cents < mine.monthly_price_cents + ent.estimated_overage_cents)
}
