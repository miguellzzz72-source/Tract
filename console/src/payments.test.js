import assert from 'node:assert/strict'
import test from 'node:test'
import { firstDay, inOrder, kept, methodName, share } from './payments.js'

test('share works on digits and never overstates', () => {
  assert.equal(share('1.99', '100.00'), '1,9%')
  assert.equal(share('3.99', '399'), '1,0%')
  assert.equal(share('0.50', '1000.00'), '0,0%')
  assert.equal(share('250.00', '100.00'), '250,0%')
  assert.equal(share('1.00', '0.00'), '')
  assert.equal(share('-1.00', '10.00'), '')
})

test('firstDay counts today as one of the days', () => {
  assert.equal(firstDay(30, new Date(2026, 11, 31)), '2026-12-02')
  assert.equal(firstDay(1, new Date(2026, 0, 1)), '2026-01-01')
  assert.equal(firstDay(0), '')
})

test('kept never says that a loss stays with somebody', () => {
  assert.equal(kept({ gross: '10.00', net: '9.50', currency: 'BRL' }), 'ficam R$ 9,50')
  assert.equal(kept({ gross: '10.00', net: '-0.50', currency: 'BRL' }), 'custou R$ 0,50')
  assert.equal(kept({ gross: '10.00', net: '10.00', currency: 'BRL' }), 'sem descontos')
})

test('inOrder shows the payment before its fee, and a later refund last', () => {
  const line = (movement, occurred_at) => ({ movement, occurred_at })
  const got = inOrder([line('fee', '2026-12-01'), line('payment', '2026-12-01'), line('refund', '2026-12-05')])
  assert.deepEqual(got.map((l) => l.movement), ['payment', 'fee', 'refund'])
})

test('an unknown method is not hidden', () => {
  assert.equal(methodName('pix'), 'Pix')
  assert.equal(methodName('oxxo'), 'oxxo')
  assert.equal(methodName(''), '')
})
