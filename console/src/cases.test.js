import assert from 'node:assert/strict'
import test from 'node:test'
import { atStake, batches, explained, hasCases, headline, whatToClose } from './cases.js'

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

test('explained counts the cases with a cause', () => {
  assert.equal(explained({ open: 11, explained: 10 }), 'A causa de 10 já foi encontrada.')
  assert.equal(explained({ open: 1, explained: 1 }), 'A causa já foi encontrada.')
  assert.equal(explained({ open: 3, explained: 3 }), 'A causa de todos já foi encontrada.')
  assert.equal(explained({ open: 3 }), '')
})

test('whatToClose only ticks and writes what is proved', () => {
  const cause = { certainty: 'proved', explanation: 'Este depósito paga 3 vendas.', exception_ids: ['a', 'b'] }
  assert.deepEqual(whatToClose({ causes: [cause] }), { ids: ['a', 'b'], ticked: true, note: 'Este depósito paga 3 vendas.' })
  assert.deepEqual(whatToClose({ causes: [{ ...cause, certainty: 'likely' }] }), { ids: ['a', 'b'], ticked: false, note: '' })
  assert.deepEqual(whatToClose({ causes: [{ certainty: 'proved', explanation: 'Tarifa.' }] }), { ids: [], ticked: true, note: 'Tarifa.' })
  assert.deepEqual(whatToClose({}), { ids: [], ticked: false, note: '' })
})

test('batches keeps every finding once and in order', () => {
  assert.deepEqual(batches(['a', 'b', 'c', 'd', 'e'], 2), [['a', 'b'], ['c', 'd'], ['e']])
  assert.deepEqual(batches([]), [])
})

test('hasCases tells an old run from a decided one', () => {
  assert.equal(hasCases({ open: 0, decided: 0 }), false)
  assert.equal(hasCases({ open: 0, decided: 3 }), true)
})
