import assert from 'node:assert/strict'
import test from 'node:test'
import { forget, fromParams, remember, remembered, toParams } from './intent.js'

function box() {
  const kept = new Map()
  return { getItem: (k) => kept.get(k) ?? null, setItem: (k, v) => kept.set(k, v), removeItem: (k) => kept.delete(k) }
}

test('the choice survives the way through sign-up, for an hour', () => {
  const storage = box()
  assert.equal(remembered(storage), null)
  remember({ plan: 'pro', interval: 'yearly' }, storage, 1000)
  assert.deepEqual(remembered(storage, 2000), { plan: 'pro', interval: 'yearly' })
  assert.equal(remembered(storage, 1000 + 61 * 60 * 1000), null)
  forget(storage)
  assert.equal(remembered(storage, 2000), null)
})

test('an address nobody wrote on the site still opens', () => {
  assert.deepEqual(fromParams(new URLSearchParams('plano=pro&ciclo=anual')), { plan: 'pro', interval: 'yearly' })
  assert.deepEqual(fromParams(new URLSearchParams('plano=gratis&ciclo=x')), { plan: 'starter', interval: 'monthly' })
  assert.deepEqual(toParams({ plan: 'pro', interval: 'yearly' }), { plano: 'pro', ciclo: 'anual' })
  const broken = { getItem: () => { throw new Error('blocked') }, setItem: () => { throw new Error('blocked') } }
  remember({ plan: 'pro' }, broken)
  assert.equal(remembered(broken), null)
})
