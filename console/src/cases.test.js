import assert from 'node:assert/strict'
import test from 'node:test'
import { atStake, batches, hasCases, headline } from './cases.js'

test('atStake shows only the side that has money', () => {
  assert.equal(atStake({ unrecorded: '809.10', unconfirmed: '0.00', currency: 'BRL' }), 'R$ 809,10')
  assert.equal(atStake({ unrecorded: '0.00', unconfirmed: '1480.00', currency: 'BRL' }), 'R$ 1.480,00')
  assert.equal(atStake({ unrecorded: '0.10', unconfirmed: '0.10', currency: 'USD' }), 'US$ 0,10 e US$ 0,10')
  assert.equal(atStake({ unrecorded: '0.00', unconfirmed: '0.00', currency: 'BRL' }), '')
})

test('headline only says the balance agrees when the server says so', () => {
  assert.equal(headline({ open: 0, offsetting: false }), 'Nenhum caso aberto')
  assert.equal(headline({ open: 2, offsetting: true }), 'O saldo bate. O dinheiro não.')
  assert.equal(headline({ open: 2, offsetting: false }), 'O dinheiro não bate')
})

test('batches keeps every finding once and in order', () => {
  assert.deepEqual(batches(['a', 'b', 'c', 'd', 'e'], 2), [['a', 'b'], ['c', 'd'], ['e']])
  assert.deepEqual(batches([]), [])
})

test('hasCases tells an old run from a decided one', () => {
  assert.equal(hasCases({ open: 0, decided: 0 }), false)
  assert.equal(hasCases({ open: 0, decided: 3 }), true)
})
