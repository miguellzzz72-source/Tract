import assert from 'node:assert/strict'
import { test } from 'node:test'
import { compareFiles, TEMPLATE } from './check.js'
import { sniffAmounts } from './amounts.js'

function fake(over = {}) {
  const calls = []
  const step = (name, answer) => async (...args) => { calls.push([name, ...args]); return typeof answer === 'function' ? answer(...args) : answer }
  return {
    calls,
    api: {
      createSource: step('create', (s) => ({ ...s, source_id: 'src_1', config: {}, active: true })),
      updateSource: step('update', (id, s) => ({ ...s, source_id: id })),
      upload: step('upload', { ingest_id: 'ing_1', record_count: 3 }),
      importBook: step('book', { imported: 3, skipped: 0 }),
      match: step('match', { run_id: 'run_1' }),
      ...over,
    },
  }
}
const files = { statement: { file: { name: 'a.csv' }, amountFormat: 'br' }, sales: { file: { name: 'b.csv' }, amountFormat: 'br' } }
const go = (api, more = {}) => compareFiles(api, { name: ' Itaú ', ...files, onStep: () => {}, onAccount: () => {}, ...more })

test('two files become one result', async () => {
  const { api, calls } = fake()
  assert.deepEqual(await go(api), { run: { run_id: 'run_1' } })
  assert.deepEqual(calls.map(([name]) => name), ['create', 'update', 'upload', 'book', 'match'])
  assert.equal(calls[0][1].name, 'Itaú')
  assert.equal(calls[1][2].config.amount_format, 'br')
  assert.deepEqual(calls[4][2], { ingest_id: 'ing_1' })
})

test('trying again does not create a second account', async () => {
  let account
  const { api, calls } = fake({ upload: async () => { throw new Error('fora do ar') } })
  await assert.rejects(go(api, { onAccount: (a) => { account = a } }))
  await assert.rejects(go(api, { known: account }))
  assert.equal(calls.filter(([name]) => name === 'create').length, 1)
  assert.equal(calls.filter(([name]) => name === 'update').length, 1)
})

test('the same statement again compares everything the account has', async () => {
  const { api, calls } = fake({ upload: async () => ({ ingest_id: 'ing_2', record_count: 0, skipped_count: 3 }) })
  await go(api, { account: { source_id: 'src_9', config: { amount_format: 'br' } } })
  assert.deepEqual(calls.map(([name]) => name), ['book', 'match'])
  assert.deepEqual(calls[1][2], {})
})

test('sales nobody could read stop before a comparison that would say everything is missing', async () => {
  const { api, calls } = fake({ importBook: async () => ({ imported: 0, skipped: 0, rejected: ['x'] }) })
  assert.deepEqual(await go(api), { problem: 'sales', rejected: ['x'] })
  assert.ok(!calls.some(([name]) => name === 'match'))
})

test('the template is read the way it is written', () => {
  assert.equal(sniffAmounts(TEMPLATE)?.format, 'br')
})
