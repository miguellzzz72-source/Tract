import assert from 'node:assert/strict'
import { test } from 'node:test'
import { domainOf, issuerFor, issuerProblem, providerOf, ssoReason } from './sso.js'

const tenant = '1b2c3d4e-0000-0000-0000-123456789abc'

test('the provider comes back from the stored address', () => {
  for (const [provider, value] of [['google', ''], ['microsoft', tenant], ['other', 'https://empresa.okta.com']]) {
    assert.deepEqual(providerOf(issuerFor(provider, value)), { provider, value })
  }
  assert.equal(providerOf(undefined).provider, 'other')
})

test('a wrong address is caught before it is sent', () => {
  assert.equal(issuerProblem('google', ''), '')
  assert.equal(issuerProblem('microsoft', ` ${tenant} `), '')
  assert.ok(issuerProblem('microsoft', 'empresa.onmicrosoft.com'))
  assert.equal(issuerProblem('other', 'https://empresa.okta.com'), '')
  assert.ok(issuerProblem('other', 'empresa.okta.com'))
  assert.ok(issuerProblem('other', 'http://empresa.okta.com'))
})

test('only known reasons are shown', () => {
  assert.ok(ssoReason('expirou'))
  for (const name of ['', undefined, 'constructor', '<b>oi</b>']) assert.equal(ssoReason(name), '')
})

test('the domain is what follows the last at sign', () => assert.equal(domainOf('Ana@Empresa.com'), 'empresa.com'))
