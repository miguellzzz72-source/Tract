import assert from 'node:assert/strict'
import test from 'node:test'
import { amount, balance, parseAmount, place, placeName, precisions, refundable, settled } from './ledger.js'

test('minor units become money without a float', () => {
  assert.equal(balance(10000, 100, 'BRL'), 'R$ 100,00')
  assert.equal(balance(-5, 100, 'BRL'), '−R$ 0,05')
  assert.equal(balance(1500, 1, 'JPY'), 'JPY 1.500')
  assert.equal(balance('123456789012345678901', 100, 'BRL'), 'R$ 1.234.567.890.123.456.789,01')
  assert.equal(amount({ amount: 12.5, precision: 100, currency: 'BRL' }), 'R$ 12,50')
  assert.deepEqual(precisions([{ currency: 'BRL', precision: 1000 }, { currency: 'BRL', precision: 100 }]), { BRL: 1000 })
})

test('a typed value is money, or nothing', () => {
  for (const [typed, want] of [['1.234,56', 1234.56], ['R$ 10', 10], ['1234.56', 1234.56], ['1.234', 1234], ['1.234.567', 1234567], ['0', null], ['0,00', null],
    ['12,345', null], ['-5', null], ['dez', null], ['', null]]) assert.equal(parseAmount(typed), want, typed)
})

test('a place can be called by its name', () => {
  assert.equal(place('Caixa da loja'), '@caixa-da-loja')
  assert.equal(place(' Comissões '), '@comissoes')
  assert.equal(place('@Banco'), '@Banco')
  assert.equal(place('bln_1'), 'bln_1')
  const known = [{ balance_id: 'bln_abcdef123456', indicator: '@caixa' }, { balance_id: 'bln_zzz999888' }]
  assert.equal(placeName('bln_abcdef123456', known), 'caixa')
  assert.equal(placeName('bln_zzz999888', known), 'Saldo 999888')
  assert.equal(placeName('@banco'), 'banco')
  assert.equal(placeName(''), 'Vários saldos')
})

test('a reservation that was confirmed is not offered again', () => {
  const list = [{ transaction_id: 'a', status: 'INFLIGHT' }, { transaction_id: 'b', status: 'APPLIED', parent_transaction: 'a' }, { transaction_id: 'c', status: 'INFLIGHT' }]
  assert.equal(settled(list[0], list), true)
  assert.equal(settled(list[2], list), false)
})

test('money is given back once', () => {
  const list = [{ transaction_id: 'txn_2', reference: 'txn_1_refund', status: 'APPLIED' }, { transaction_id: 'txn_1', reference: 'a', status: 'APPLIED' },
    { transaction_id: 'txn_3', reference: 'b', status: 'APPLIED' }, { transaction_id: 'txn_4', reference: 'c', status: 'REJECTED' }]
  assert.deepEqual(list.map((t) => refundable(t, list)), [false, false, true, false])
})
