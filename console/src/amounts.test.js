import assert from 'node:assert/strict'
import test from 'node:test'
import { formatProblem, sniffAmounts } from './amounts.js'

test('the convention is read from the file', () => {
  const is = (text, format, json) => assert.equal(sniffAmounts(text, json)?.format, format, text)
  is('data;valor\n05/12/2026;150,00\n06/12/2026;-1.234,56', 'br')
  is('data,valor\n2026-12-05,"R$ 1.234,56"\n2026-12-06,"-9,90"', 'br')
  is('date,amount\n2026-12-05,150.00\n2026-12-06,-9.90', 'plain')
  is('date;amount\n2026-12-05;1,234.56\n2026-12-06;9.90', 'us')
  is('date\tamount\n2026-12-05\t(150.00)', 'plain')
  is('[{"amount": "150.00", "date": "2026-12-05"},{"amount": -9.9}]', 'plain', true)
  is('[{"valor": "1.234,56"}]', 'br', true)
})

test('it does not guess', () => {
  const none = (text) => assert.equal(sniffAmounts(text), null, text)
  none('data;valor\n05/12/2026;1.500')
  none('data;valor\n05/12/2026;1500')
  none('data;valor\n05/12/2026;150,00\n06/12/2026;150.00')
  none('')
})

test('a choice the file contradicts is refused', () => {
  const csv = { name: 'livro.CSV' }
  assert.match(formatProblem(csv, 'br', { format: 'plain', sample: '150.00' }), /150\.00/)
  assert.match(formatProblem(csv, '', null), /Escolha/)
  assert.equal(formatProblem(csv, 'br', { format: 'br', sample: '1,00' }), '')
  assert.equal(formatProblem(csv, 'us', { format: 'plain', sample: '1.00' }), '')
  assert.equal(formatProblem({ name: 'x.ofx' }, '', null), '')
})
