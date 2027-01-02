import assert from 'node:assert/strict'
import test from 'node:test'
import { centsExample, headersOf, kindsToAsk, pagesSay, pick, problemOf } from './connector.js'

test('headersOf writes the credential once, however it was pasted', () => {
  const form = { secret: ' abc ', header: 'X-Api-Key ', user: 'ana' }
  assert.deepEqual(headersOf({ ...form, auth: 'bearer' }), { Authorization: 'Bearer abc' })
  assert.deepEqual(headersOf({ ...form, auth: 'bearer', secret: 'Bearer abc' }), { Authorization: 'Bearer abc' })
  assert.deepEqual(headersOf({ ...form, auth: 'header' }), { 'X-Api-Key': 'abc' })
  assert.deepEqual(headersOf({ ...form, auth: 'basic', secret: 'açaí' }), { Authorization: `Basic ${Buffer.from('ana:açaí').toString('base64')}` })
  assert.deepEqual(headersOf({ ...form, auth: 'none' }), {})
})

test('pick forgets what was said about the field it replaces', () => {
  const config = { field_map: { amount: 'total', direction: 'type' }, amount_format: 'minor', outgoing: ['fee'] }
  assert.deepEqual(pick(config, 'amount', 'net'), { field_map: { amount: 'net', direction: 'type' }, amount_format: '', outgoing: ['fee'] })
  assert.deepEqual(pick(config, 'direction', ''), { field_map: { amount: 'total' }, amount_format: 'minor', outgoing: [] })
})

test('kindsToAsk leaves credit and debit alone', () => {
  const of = (values) => kindsToAsk({ fields: [{ path: 'type', values }] }, { field_map: { direction: 'type' } })
  assert.deepEqual(of(['CREDIT', 'Débito']), [])
  assert.deepEqual(of(['payment', 'refund']), ['payment', 'refund'])
  assert.deepEqual(kindsToAsk({ fields: [] }, { field_map: {} }), [])
})

test('centsExample reads one amount in both ways', () => {
  const preview = { fields: [{ path: 'amount', sample: '12990' }] }
  assert.deepEqual(centsExample(preview, { field_map: { amount: 'amount' } }), { raw: '12990', cents: '129.90', whole: '12990.00' })
  assert.equal(centsExample(preview, { field_map: {} }), null)
})

test('pagesSay warns when the statement may be cut', () => {
  assert.equal(pagesSay({ count: 50, second_page: 20 }).ok, true)
  assert.equal(pagesSay({ count: 50, may_have_more: true }).ok, null)
  assert.match(pagesSay({ count: 30, total: 208, may_have_more: true }).text, /208 linhas, e vieram 30/)
  assert.equal(pagesSay({ count: 50, second_page_problem: 'same' }).ok, false)
  assert.equal(pagesSay({ count: 7, second_page: null }).ok, true)
})

test('problemOf explains what the server answered', () => {
  assert.match(problemOf('reconciliation: invalid source: the answer has no list of records'), /sem uma lista/)
  assert.match(problemOf('fetch x: reconciliation: the provider could not be reached: unexpected status 404'), /404/)
  assert.equal(problemOf('something else'), '')
})
