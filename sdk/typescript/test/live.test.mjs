// Runs against a real server when TRACT_URL and TRACT_API_KEY are set. The key is of an account.
import assert from 'node:assert/strict'
import test from 'node:test'
import { Tract, money } from '../dist/index.js'

const run = `ts-${Date.now()}`
const statement = `date;amount;reference;description\n2026-12-01;100.00;${run}-1;Pix 1\n2026-12-02;50.00;${run}-2;Pix 2\n2026-12-03;-3.50;${run}-t;Tarifa\n`
const sales = `date;amount;reference;description\n2026-12-01;100.00;${run}-1;Venda 1\n2026-12-02;50.00;${run}-2;Venda 2\n`

test('a real server', { skip: !process.env.TRACT_URL && 'TRACT_URL is not set' }, async (t) => {
  const tract = new Tract()
  const move = (reference, value, more) => ({ ...money(value, 'BRL'), source: `@${run}-clientes`, destination: `@${run}-caixa`, reference: `${run}-${reference}`, description: 'Venda', skip_queue: true, allow_overdraft: true, ...more })

  await t.test('money moves, and moves back', async () => {
    const made = await tract.transactions.create(move('a', '150.00'))
    assert.equal(made.status, 'APPLIED')
    assert.equal(made.precise_amount, 15000)
    await assert.rejects(tract.transactions.create(move('a', '150.00')), { code: 'TXN_DUPLICATE_REFERENCE' })
    assert.equal((await tract.transactions.byReference(`${run}-a`)).transaction_id, made.transaction_id)
    assert.equal((await tract.balances.byName(`@${run}-caixa`, 'BRL')).balance, 15000)
    await tract.transactions.refund(made.transaction_id, { skip_queue: true })
    assert.equal((await tract.balances.byName(`@${run}-caixa`, 'BRL')).balance, 0)
  })

  await t.test('money is held, and then taken', async () => {
    const held = await tract.transactions.create(move('b', '20.00', { inflight: true }))
    assert.equal(held.status, 'INFLIGHT')
    await tract.transactions.settle(held.transaction_id, { status: 'commit', skip_queue: true })
    assert.equal((await tract.balances.byName(`@${run}-caixa`, 'BRL')).balance, 2000)
  })

  await t.test('a list goes over its pages', async () => {
    for (const n of [1, 2, 3]) await tract.transactions.create(move(`c${n}`, '1.00'))
    const found = []
    for await (const one of tract.transactions.listAll({ limit: 2, reference_like: `${run}-c%` })) found.push(one.reference)
    assert.deepEqual(found.sort(), [1, 2, 3].map((n) => `${run}-c${n}`))
  })

  await t.test('two files are compared', async () => {
    const files = { statement: { name: 'extrato.csv', data: statement }, sales: { name: 'vendas.csv', data: sales }, account: run, amountFormat: 'plain' }
    const { findings, balanced } = await tract.check(files)
    assert.equal(balanced, false)
    assert.deepEqual(findings.map((f) => [f.kind, f.amount]), [['missing_in_ledger', '-3.50']])
    assert.equal((await tract.check(files)).findings.length, 1, 'the same files change nothing')
  })
})
