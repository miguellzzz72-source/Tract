import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { MAX_SELECTED, collectOpen, outcome, question, toggle } from './selection.js'

test('toggling keeps the old selection as it was', () => {
  const none = new Set()
  const one = toggle(none, 'a')
  assert.deepEqual([...one], ['a'])
  assert.equal(none.size, 0)
  assert.deepEqual([...toggle(one, 'a')], [])
})

const server = (total, calls = []) => async (offset, limit) => {
  calls.push([offset, limit])
  return Array.from({ length: Math.max(0, Math.min(limit, total - offset)) }, (_, i) => ({ exception_id: `exc_${offset + i}` }))
}

test('selecting everything walks every page of the filter', async () => {
  const calls = []
  const { ids, more } = await collectOpen(server(503, calls))
  assert.equal(ids.size, 503)
  assert.equal(more, false)
  assert.deepEqual(calls, [[0, 500], [500, 500]])
})

test('selecting everything stops at the limit of one request and says so', async () => {
  const limits = readFileSync(new URL('../../reconciliation/exceptions_bulk.go', import.meta.url), 'utf8')
  assert.equal(Number(/const MaxBulkFindings = (\d+)/.exec(limits)[1]), MAX_SELECTED)
  const exact = await collectOpen(server(1000))
  assert.deepEqual([exact.ids.size, exact.more], [1000, false])
  const over = await collectOpen(server(1001))
  assert.deepEqual([over.ids.size, over.more], [1000, true])
  assert.equal((await collectOpen(server(0))).ids.size, 0)
})

test('the confirmation states the count', () => {
  assert.equal(question('resolved', 503), 'Marcar 503 achados como resolvidos? Não dá para desfazer.')
  assert.equal(question('resolved', 1), 'Marcar 1 achado como resolvido? Não dá para desfazer.')
  assert.equal(question('ignored', 1200), 'Dispensar 1.200 achados? Não dá para desfazer.')
})

test('the outcome says what changed and what did not', () => {
  assert.deepEqual(outcome({ status: 'resolved', changed: 503, skipped: 0 }), { title: '503 achados resolvidos', left: '' })
  assert.deepEqual(outcome({ status: 'ignored', changed: 1, skipped: 1 }),
    { title: '1 achado dispensado', left: '1 ficou como estava, porque já tinha sido decidido.' })
  assert.deepEqual(outcome({ status: 'resolved', changed: 0, skipped: 3 }),
    { title: 'Nenhum achado mudou', left: '3 ficaram como estavam, porque já tinham sido decididos.' })
})
