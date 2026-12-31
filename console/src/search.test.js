import assert from 'node:assert/strict'
import test from 'node:test'
import { find, things } from './search.js'

const owner = { can: () => true, canWrite: true, isOwner: true, deployment: { billing_enabled: true } }
const names = (typed, who = owner, sources) => find(things(who, sources), typed).map((i) => i.name)

test('it finds without accents, by other names, and by the start first', () => {
  assert.equal(names('concilia')[0], 'Conciliações')
  assert.ok(names('cnpj').includes('Sua empresa'))
  assert.equal(names('conta')[0] !== undefined, true)
  assert.deepEqual(names('nada disso existe'), [])
  assert.equal(names('itau', owner, [{ name: 'Itaú conta movimento', source_id: 's1' }])[0], 'Itaú conta movimento')
})

test('it does not offer what a reader cannot do', () => {
  const reader = { can: () => false, canWrite: false, isOwner: false, deployment: {} }
  assert.ok(things(reader).every((i) => i.group === 'Ver'))
  assert.deepEqual(names('plano', reader), [])
})
