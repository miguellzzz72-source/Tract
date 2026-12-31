import assert from 'node:assert/strict'
import test from 'node:test'
import { firstLines, peekFile } from './peek.js'

test('a statement shows its day, its words and its amount', () => {
  assert.deepEqual(firstLines('Data;Descrição;Valor\n02/12/2026;PIX PEDIDO 1001;150,00\n05/12/2026;"Tarifa; mensal";-29,90\n'), [
    { date: '02/12/2026', text: 'PIX PEDIDO 1001', amount: '150,00' },
    { date: '05/12/2026', text: 'Tarifa; mensal', amount: '-29,90' },
  ])
  assert.deepEqual(firstLines('date,order,amount\n2026-12-02,1001,"R$ 1.234,56"'), [{ date: '2026-12-02', text: '1001', amount: 'R$ 1.234,56' }])
})

test('what comes before the table and the running balance are left out', () => {
  assert.deepEqual(firstLines('Agência;1234\nPeríodo;01/12 a 31/12\nData;Histórico;Valor;Saldo\n02/12/2026;Pix;10,00;1.010,00'), [
    { date: '02/12/2026', text: 'Pix', amount: '10,00' }])
})

test('OFX', () => {
  assert.deepEqual(firstLines('<STMTTRN>\n<TRNTYPE>CREDIT\n<DTPOSTED>20261202120000[-3:BRT]\n<TRNAMT>150.00\n<MEMO>Pix pedido 1001\n</STMTTRN>', true), [
    { date: '02/12/2026', text: 'Pix pedido 1001', amount: '150.00' }])
})

test('a file that cannot be read shows nothing', async () => {
  assert.deepEqual(firstLines('Nome;Cidade\nAna;Recife'), [])
  assert.deepEqual(firstLines(''), [])
  assert.deepEqual(await peekFile(new File([new Uint8Array([80, 75, 3, 4])], 'x.xlsx')), [])
  const old = new File([new Uint8Array([...'data;d;valor\n02/12/2026;Cr'].map((c) => c.charCodeAt(0))), new Uint8Array([0xe9]), 'dito em conta;1,00\n'], 'x.csv')
  assert.equal((await peekFile(old))[0].text, 'Crédito em conta')
})
