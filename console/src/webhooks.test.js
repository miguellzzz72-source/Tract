import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { eventName, events, standing, usual, what } from './webhooks.js'

test('every event the server sends has a name here', () => {
  const spec = readFileSync(new URL('../../openapi/tract.yaml', import.meta.url), 'utf8')
  const listed = spec.match(/enum: \[(reconciliation\.completed[^\]]+)\]/)[1].split(', ')
  assert.deepEqual(Object.keys(events), listed)
  assert.ok(usual.every((event) => events[event]))
  assert.equal(eventName('new.thing'), 'new.thing')
})

test('a delivery says how it went', () => {
  assert.equal(what({ status: 'pending', attempts: 0 }), 'A caminho')
  assert.equal(what({ status: 'pending', attempts: 2, problem: 'status', response: 500 }), 'Vai tentar de novo. O seu sistema respondeu 500.')
  assert.equal(what({ status: 'failed', attempts: 8, problem: 'timeout' }), 'Não chegou. Demorou mais de 10 segundos para responder.')
  assert.equal(what({ status: 'delivered', attempts: 1, response: 204 }), 'Entregue, resposta 204')
  assert.equal(what({ status: 'failed', attempts: 1, problem: 'new' }), 'Não chegou.')
})

test('an address says how it is doing', () => {
  assert.equal(standing({ active: true })[1], 'Ligado')
  assert.equal(standing({ active: true, failing_since: 'x' })[0], 'flagged')
  assert.match(standing({ active: false, gave_up_at: 'x' })[1], /5 dias/)
  assert.equal(standing({ active: false })[1], 'Desligado')
})
