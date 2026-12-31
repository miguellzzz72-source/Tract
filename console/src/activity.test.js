import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { actions, actorName, describe, kinds, range } from './activity.js'

test('every action the server records has a name here', () => {
  const source = readFileSync(new URL('../../api/audit.go', import.meta.url), 'utf8')
  const table = source.slice(source.indexOf('var auditedRoutes'), source.indexOf('var unauditedRoutes'))
  const recorded = new Set([...table.matchAll(/:\s+"([a-z]+\.[a-z_]+)"/g)].map((m) => m[1]))
  assert.ok(recorded.size > 40)
  assert.deepEqual([...recorded].sort(), Object.keys(actions).sort())
  for (const action of recorded) assert.ok(kinds[action.split('.')[0]], action)
})

test('an event reads like a sentence', () => {
  assert.deepEqual(describe({ action: 'user.changed', target_name: 'Bia (bia@loja.com)', details: { role: 'finance', password: 'yes' } }),
    { title: 'Mudou o usuário Bia (bia@loja.com)', lines: ['Papel: Financeiro', 'Senha trocada'] })
  assert.deepEqual(describe({ action: 'key.revoked', target_id: 'api_key_1' }), { title: 'Revogou a chave de API api_key_1', lines: [] })
  assert.deepEqual(describe({ action: 'billing.payment_settled', target_id: 'TRACTX', target_name: 'Loja', details: { status: 'paid', amount: '497.00' } }),
    { title: 'Conferiu a cobrança de Loja', lines: ['Pagamento confirmado', 'R$ 497,00'] })
})

test('what is not known yet is shown as it came', () => {
  assert.deepEqual(describe({ action: 'new.thing', details: { constructor: 'x' } }), { title: 'new.thing', lines: ['constructor: x'] })
  assert.equal(actorName(undefined), 'Alguém sem identificação')
})

test('the last day of a period is included', () => {
  const { from, to } = range('2027-01-31', '2027-01-31')
  assert.equal(new Date(to) - new Date(from), 24 * 3600 * 1000)
  assert.deepEqual(range('', ''), { from: '', to: '' })
})
