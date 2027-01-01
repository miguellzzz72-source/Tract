import assert from 'node:assert/strict'
import { test } from 'node:test'
import { standing } from './standing.js'

const run = (run_id, source_id, ingest_id, status = 'completed') => ({ run_id, source_id, ingest_id, status })
const kept = (...runs) => standing(runs).map((r) => r.run_id).join(' ')

test('each statement counts by its last reconciliation', () => {
  assert.equal(kept(run('4', 'bank', 'feb'), run('3', 'bank', 'jan'), run('2', 'card', 'jan'), run('1', 'bank', 'jan')), '4 3 2')
})

test('one of the whole source covers the ones before it, and only there', () => {
  assert.equal(kept(run('5', 'bank', 'feb'), run('4', 'bank'), run('3', 'bank', 'jan'), run('2', 'bank'), run('1', 'card', 'jan')), '5 4 1')
})

test('one that failed says nothing', () => {
  assert.equal(kept(run('2', 'bank', 'jan', 'failed'), run('1', 'bank', 'jan')), '1')
})
