import assert from 'node:assert/strict'
import test from 'node:test'
import { contractMessage, decimalText, toContract, toForm } from './fees.js'

test('reads numbers the Brazilian way', () => {
  assert.equal(decimalText('R$ 1.234,56'), '1234.56')
  assert.equal(decimalText('0,99%'), '0.99')
  assert.equal(decimalText('2.9'), '2.9')
})

test('a saved contract comes back unchanged through the form', () => {
  const contract = {
    termos_taxa: ['taxa'],
    feriados: ['2026-12-25'],
    meios: [{
      nome: 'Cartão', reconhecer: ['cartao', 'credito'], percentual: '2.99', fixo: '0.49', prazo_dias: 30,
      dias: 'uteis', vigencia_inicio: '2026-01-01', parcelas_de: 2, parcelas_ate: 12,
    }],
  }
  assert.deepEqual(toContract(toForm(contract)), contract)
})

test('leaves out what was not filled and names the method by itself', () => {
  const form = toForm()
  form.lines[0].nome = 'Pix'
  form.lines[0].percentual = '0,99'
  assert.deepEqual(toContract(form).meios, [{ nome: 'Pix', reconhecer: ['Pix'], percentual: '0.99' }])
})

test('takes the sentence out of the API error', () => {
  assert.equal(contractMessage('reconciliation: invalid source: contrato: meio "Pix": fixo'), 'meio "Pix": fixo')
  assert.equal(contractMessage('other'), '')
})
