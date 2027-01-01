import assert from 'node:assert/strict'
import test from 'node:test'
import { bill, cheaper, daysLeft, included, sellable } from './plans.js'

const starter = { id: 'starter', name: 'Starter', monthly_price_cents: 49700, yearly_price_cents: 497000, included_lines: 5000,
  overage_per_line_cents: 5, extra_user_cents: 2900, extra_connection_cents: 4900,
  limits: { users: 5, connections: 3, transactions: 20000, activity_days: 365, company_login: false, license: false } }
const pro = { ...starter, id: 'pro', name: 'Pro', extra_connection_cents: 0,
  limits: { users: 15, connections: -1, transactions: 100000, activity_days: 1825, company_login: true, license: true } }

// The same cases as TestPlanPriceWithExtras on the server.
test('what is shown is what the server charges', () => {
  assert.equal(bill(starter, 'monthly', { users: 0, connections: 0 }).total, 49700)
  assert.equal(bill(starter, 'monthly', { users: 2, connections: 1 }).total, 49700 + 2 * 2900 + 4900)
  assert.equal(bill(starter, 'yearly', { users: 2, connections: 1 }).total, 10 * (49700 + 2 * 2900 + 4900))
  assert.equal(bill(starter, 'monthly', { users: 2, connections: 0 }).lines.length, 2)
})

test('an extra the plan does not sell is neither charged nor asked for', () => {
  assert.equal(bill(pro, 'monthly', { users: 1, connections: 4 }).total, 49700 + 2900)
  assert.deepEqual(sellable(pro, { users: 1, connections: 4 }), { users: 1, connections: 0 })
})

test('limits are written out', () => {
  const words = (plan) => included(plan).flatMap((g) => g.items).join('\n')
  assert.match(words(starter), /5\.000 linhas/)
  assert.match(words(starter), /3 meios de pagamento/)
  assert.match(words(starter), /último ano/)
  assert.doesNotMatch(words(starter), /Login da empresa/)
  assert.match(words(pro), /conectados sem limite/)
  assert.match(words(pro), /últimos 5 anos/)
  assert.match(words(pro), /Login da empresa/)
})

test('the last day still counts', () => {
  const now = Date.parse('2027-01-10T12:00:00Z')
  assert.equal(daysLeft('2027-01-10T18:00:00Z', now), 1)
  assert.equal(daysLeft('2027-01-12T12:00:00Z', now), 2)
  assert.equal(daysLeft('2027-01-01T00:00:00Z', now), 0)
})

test('a bigger plan is suggested only when it costs less', () => {
  const plans = [starter, { ...pro, self_serve: true, monthly_price_cents: 149700, included_lines: 50000 }]
  const using = (lines) => ({ plan_id: 'starter', used_lines: lines, overage_lines: Math.max(0, lines - 5000), estimated_overage_cents: Math.max(0, lines - 5000) * 5 })
  assert.equal(cheaper(plans, using(4000)), undefined)
  assert.equal(cheaper(plans, using(25000)), undefined, 'the same price is not cheaper')
  assert.equal(cheaper(plans, using(25001)).id, 'pro')
  assert.equal(cheaper(plans, using(90000)), undefined, 'it would go over that one too')
})
