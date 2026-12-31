import assert from 'node:assert/strict'
import test from 'node:test'
import { countries, phone, taxId } from './company.js'

test('a CPF and a CNPJ get their punctuation while being typed', () => {
  assert.equal(taxId('5299'), '529.9')
  assert.equal(taxId('52998224725'), '529.982.247-25')
  assert.equal(taxId('112223330001'), '11.222.333/0001')
  assert.equal(taxId('11.222.333/0001-81'), '11.222.333/0001-81')
  assert.equal(taxId('12abc34501de35'), '12.ABC.345/01DE-35')
})

test('a phone can be typed, pasted and read back', () => {
  assert.equal(phone('8', 'BR'), '8')
  assert.equal(phone('8133330000', 'BR'), '(81) 3333-0000')
  assert.equal(phone('+5581999990000', 'BR'), '(81) 99999-0000')
  assert.equal(phone('+351 912 345 678', 'PT'), '+351 912 345 678')
})

test('Brazil comes first', () => {
  assert.deepEqual(countries()[0], ['BR', 'Brasil'])
  assert.ok(countries().length > 200)
})
