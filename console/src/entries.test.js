import assert from 'node:assert/strict'
import test from 'node:test'
import { entryLabel, entryTitle, groupNames, lineTitle, withoutIds } from './entries.js'

const hash = 'ab12'.repeat(8)

test('an entry of the book is called by what a person wrote on it', () => {
  for (const [entry, title, label] of [
    [{ reference: 'PED-1', description: 'Venda 1', external_id: 'NF-9' }, 'PED-1', 'PED-1, Venda 1'],
    [{ reference: '', description: 'Venda 1', external_id: 'NF-9' }, 'Venda 1', 'Venda 1'],
    [{ external_id: 'NF-9' }, 'NF-9', 'NF-9'],
    [{ reference: 'PED-1', description: 'PED-1' }, 'PED-1', 'PED-1'],
    [{ external_id: hash }, 'Lançamento sem identificação', 'Lançamento sem identificação'],
    [{ external_id: `derived_${hash}` }, 'Lançamento sem identificação', 'Lançamento sem identificação'],
    [undefined, 'Lançamento', 'Lançamento'],
  ]) {
    assert.equal(entryTitle(entry), title)
    assert.equal(entryLabel(entry), label)
  }
})

test('a statement line never shows an identifier made up by the server', () => {
  assert.equal(lineTitle({ reference: 'DOC-1', external_id: 'TX-1' }), 'DOC-1')
  assert.equal(lineTitle({ external_id: 'TX-1', description: 'Pix' }), 'TX-1')
  assert.equal(lineTitle({ external_id: hash, description: 'Pix' }), 'Pix')
  assert.equal(lineTitle({ external_id: hash }), 'Linha sem identificação')
  assert.equal(lineTitle(undefined, 'TX-1'), 'TX-1')
  assert.equal(lineTitle(undefined, hash), 'Linha sem identificação')
})

test('a group is named once for each different entry', () => {
  const refs = (...names) => names.map((reference) => ({ reference }))
  assert.equal(groupNames(refs('LOTE-7', 'LOTE-7')), 'LOTE-7')
  assert.equal(groupNames(refs('A', 'B', 'C')), 'A, B, C')
  assert.equal(groupNames(refs('A', 'B', 'C', 'D', 'E')), 'A, B, C e mais 2')
  assert.equal(groupNames([]), '')
})

test('internal identifiers leave a sentence, known or not', () => {
  const finding = {
    internal_ids: ['cand_1', 'cand_12', 'txn_9'],
    ledger_entries: [{ internal_id: 'cand_1', reference: 'PED-1' }, { internal_id: 'cand_12', description: 'Venda $& 12' }],
  }
  assert.equal(withoutIds('chose cand_1, cand_12 and txn_9', finding), 'chose PED-1, Venda $& 12 and Lançamento')
  assert.equal(withoutIds('nothing here', {}), 'nothing here')
})
