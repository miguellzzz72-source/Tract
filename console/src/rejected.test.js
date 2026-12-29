import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { rejectedCount, rejectedLine, rejectedLines } from './rejected.js'

test('a rejected line says where it is and why, in Portuguese', () => {
  for (const [line, where, why] of [
    [{ row: 5, reason: 'reconciliation: amount is not a number: "abc"' }, 'Linha 5', 'O valor "abc" não é um número'],
    [{ row: 6, reason: 'reconciliation: empty amount: amount is required' }, 'Linha 6', 'O valor está em branco'],
    [{ row: 7, reason: 'reconciliation: empty amount: date is required' }, 'Linha 7', 'A data está em branco'],
    [{ row: 8, reason: 'reconciliation: empty amount: "32/01/2026" is not a recognised date' }, 'Linha 8', '"32/01/2026" não é uma data reconhecida'],
    [{ row: 9, reason: 'reconciliation: amount carries more than one sign: "(-1,00)"' }, 'Linha 9', 'O valor "(-1,00)" tem mais de um sinal'],
    [{ row: 10, reason: 'reconciliation: amount has more decimals than the precision allows: "1,234" with precision 100' }, 'Linha 10', 'O valor "1,234" tem casas decimais demais'],
    [{ row: 11, reason: 'reconciliation: amount exceeds the representable range: "9"' }, 'Linha 11', 'O valor "9" é grande demais'],
    [{ row: 12, reason: 'reconciliation: unknown amount format: "(12" has an unbalanced parenthesis' }, 'Linha 12', 'O valor "(12" abre ou fecha um parêntese sem o par'],
    [{ row: 13, reason: 'reconciliation: amount "150.00" contradicts amount_format br (expected a value like 1.500,00 or 1500,00)' }, 'Linha 13', 'O valor "150.00" não segue o formato escolhido, como 1.500,00 ou 1500,00'],
    [{ row: 14, reason: 'reconciliation: empty amount: credit and debit are both empty or zero' }, 'Linha 14', 'O crédito e o débito estão em branco ou zerados'],
    [{ row: 15, reason: 'reconciliation: amount carries more than one sign: credit "10,00" and debit "5,00" are both filled' }, 'Linha 15', 'O crédito "10,00" e o débito "5,00" estão preenchidos na mesma linha'],
    [{ row: 16, reason: 'reconciliation: amount carries more than one sign: credit "-10,00" is negative' }, 'Linha 16', 'O crédito "-10,00" é negativo'],
    [{ row: 17, reason: 'reconciliation: amount carries more than one sign: direction "D" contradicts the credit or debit column' }, 'Linha 17', 'O tipo "D" contradiz a coluna em que o valor está'],
    [{ reason: 'item 0: reconciliation: empty amount: amount is required' }, 'Item 1', 'O valor está em branco'],
    [{ reason: 'item 2: not an object' }, 'Item 3', 'Não é um registro'],
    [{ reason: 'transaction FIT-1: reconciliation: empty amount: TRNAMT is required' }, 'Transação FIT-1', 'O valor está em branco'],
    [{ reason: 'transaction FIT-1: reconciliation: empty amount: DTPOSTED is required' }, 'Transação FIT-1', 'A data está em branco'],
    [{ reason: 'required column "date" not found' }, '', 'O arquivo não tem uma coluna de data'],
    [{ reason: 'required column "amount" not found' }, '', 'O arquivo não tem uma coluna de valor'],
    [{ row: 3, reason: 'a sentence nobody translated' }, 'Linha 3', 'a sentence nobody translated'],
  ]) assert.deepEqual(rejectedLine(line), { where, why })
})

test('a refused PDF says what to do, and where it does not add up', () => {
  for (const [reason, why] of [
    ['reconciliation: the PDF is protected by a password; save a copy without it', /protegido por senha.*cópia sem senha/],
    ['reconciliation: the PDF has no text to read, as when a page was scanned', /não tem texto para ler, como/],
    ['reconciliation: the PDF has no text to read, as when a page was scanned (page 3: it has only an image)', /na página 3/],
    ['reconciliation: the PDF is too large or takes too long to read', /200 páginas/],
    ['reconciliation: the PDF is damaged or built in a way that cannot be read safely', /danificado/],
    ['reconciliation: the PDF is damaged or built in a way that cannot be read safely (page 2: it has amounts or dates that do not show)', /página 2 do PDF tem valores ou datas que não aparecem/],
    ['reconciliation: the PDF is damaged or built in a way that cannot be read safely (page 1: it has a form, a stamp or a note over the text)', /carimbo ou anotação/],
    ['reconciliation: the table of movements in the PDF was not recognised', /não foi reconhecida\./],
    ['reconciliation: the table of movements in the PDF was not recognised (page 2: a row has no date)', /não foi reconhecida na página 2/],
    ['reconciliation: the PDF does not print the opening balance and a balance after the last movement, so what was read cannot be checked', /saldo anterior e um saldo depois do último lançamento/],
    ['reconciliation: a movement of the PDF cannot be stored, so none was: row 3: reconciliation: amount is not a number: "x"', /nenhum foi/],
    ['reconciliation: the PDF does not add up: on page 2 (2026-11-05) the balance is 1108.00, but the movements read give 1180.00, a difference of -72.00',
      /página 2, em 05\/11\/2026, o saldo impresso é 1\.108,00, mas os lançamentos lidos dão 1\.180,00 \(diferença de −72,00\)/],
    ['reconciliation: the PDF does not add up: on page 1 (2026-11-05) the total of debits is 5.00, but the movements read give 4.00, a difference of 1.00', /o total de débitos impresso/],
  ]) {
    const { where, why: said } = rejectedLine({ reason })
    assert.equal(where, '')
    assert.match(said, why)
  }
  const go = ['pdf_text', 'pdf_paint', 'pdf_pages', 'pdf_table', 'pdf_balance', 'pdf'].map((f) => readFileSync(new URL(`../../reconciliation/${f}.go`, import.meta.url), 'utf8')).join('')
  for (const said of [
    'it has amounts or dates that do not show', 'it has a form, a stamp or a note over the text', 'the PDF is protected by a password', 'the PDF has no text to read', 'the PDF is too large or takes too long to read', 'the PDF is damaged or built',
    'the table of movements in the PDF was not recognised', 'the PDF does not print the opening balance', 'a movement of the PDF cannot be stored',
    'the PDF does not add up: on page %d (%s) the %s is %s, but the movements read give %s, a difference of %s',
  ]) assert.ok(go.includes(said), said)
})

test('the import of the book answers sentences, which read the same', () => {
  assert.deepEqual(rejectedLine('row 3: reconciliation: amount is not a number: "x"'), { where: 'Linha 3', why: 'O valor "x" não é um número' })
})

test('an ingest lists what the server kept and how many there were', () => {
  const ingest = { rejected_count: 130, rejected: [{ row: 2, reason: 'reconciliation: empty amount: date is required' }] }
  assert.equal(rejectedCount(ingest), 130)
  assert.deepEqual(rejectedLines(ingest), [{ where: 'Linha 2', why: 'A data está em branco' }])
  assert.equal(rejectedCount({ record_count: 3 }), 0)
  assert.deepEqual(rejectedLines({}), [])
})

test('an ingest from before the list existed is read from its summary', () => {
  const old = {
    status: 'completed',
    error: '7 row(s) rejected: row 3: reconciliation: amount is not a number: "a; b"; row 4: reconciliation: empty amount: date is required; and 5 more',
  }
  assert.equal(rejectedCount(old), 7)
  assert.deepEqual(rejectedLines(old), [
    { where: 'Linha 3', why: 'O valor "a; b" não é um número' }, { where: 'Linha 4', why: 'A data está em branco' },
  ])
  assert.equal(rejectedCount({ status: 'failed', error: 'reconciliation: the host could not be reached' }), 0)
})

// The reasons come from the parsers. These are the formats as the server prints them today.
test('the server still says what the translation expects', () => {
  const source = ['ingest.go', 'credit_debit.go', 'model.go', 'ofx.go', 'service.go', 'rejected.go']
    .map((f) => readFileSync(new URL(`../../reconciliation/${f}`, import.meta.url), 'utf8')).join('\n')
  for (const text of [
    'row %d: %v', '%w: %s is required', '%w: %q is not a recognised date', 'required column %q not found', 'item %d: %w', 'item %d: not an object',
    'transaction %s: %w: TRNAMT is required', 'transaction %s: %w: DTPOSTED is required', '%w: %q has an unbalanced parenthesis',
    '%w: %q with precision %d', 'reconciliation: amount %q contradicts amount_format %s (expected a value like %s)',
    'reconciliation: empty amount', 'reconciliation: amount is not a number', 'reconciliation: amount carries more than one sign',
    'reconciliation: amount has more decimals than the precision allows', 'reconciliation: amount exceeds the representable range',
    '%w: credit and debit are both empty or zero', '%w: credit %q and debit %q are both filled', '%w: credit %q is negative',
    '%w: direction %q contradicts the credit or debit column',
    '%d row(s) rejected: ', '; and %d more',
  ]) assert.ok(source.includes(`"${text}"`), text)
})
