import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { errorText, findingExplanation, signalDetail } from './texts.js'
import { day, decimal, distance, money, subtract } from './format.js'
import { parse } from './router.js'

// The sentences come from reconciliation/match.go and exceptions.go. These are the
// formats as the server prints them today.
test('signals are told in Portuguese', () => {
  for (const [english, portuguese] of [
    ['amount 1284.90 matches exactly', 'Valor 1.284,90 confere exatamente'],
    ['amount differs by 21.98, within the 25.00 tolerance', 'Valor difere em 21,98, dentro da tolerância de 25,00'],
    ['reference "PED-1" matches', 'Referência PED-1 confere'],
    ['reference "1" is contained in "PED-1"', 'Referência 1 está contida em PED-1'],
    ['0s apart', 'Mesma data'],
    ['24h apart', '24 horas de diferença'],
    ['3d apart', '3 dias de diferença'],
    ['shares pedido, 4471', 'Termos em comum: pedido, 4471'],
    ['another free candidate scored 97, within 1 point(s)', 'Outro lançamento livre fez 97 pontos, a no máximo 1 deste'],
    ['a sentence nobody translated', 'a sentence nobody translated'],
  ]) assert.equal(signalDetail(english), portuguese)
})

test('findings are told in Portuguese', () => {
  for (const [english, portuguese] of [
    ['statement line "TAR-1" of -37.80 on 2020-01-16 has no ledger transaction inside the matching window',
      'A linha TAR-1, de −37,80 em 16/01/2020, não tem lançamento no livro.'],
    ['ledger transaction "PED-2" of 159.90 on 2020-01-15 has no statement line',
      'O lançamento PED-2, de 159,90 em 15/01/2020, não aparece no extrato.'],
    ['statement line "P" of 10.00 matches more than one ledger transaction equally well; the matcher chose cand_1 but cannot justify it',
      'A linha P, de 10,00, combina igualmente bem com mais de um lançamento.'],
    ['statement line "P" differs from ledger cand_1 by -21.98 (statement 618.02, ledger 640.00)',
      'A linha P está com 618,02 no extrato e 640,00 no livro: diferença de −21,98.'],
    ['statement line "P" is 5d away from ledger cand_1', 'A linha P está a 5 dias do lançamento no livro.'],
  ]) assert.equal(findingExplanation({ explanation: english }), portuguese)
  const unnamed = { explanation: `statement line ${'ab12'.repeat(8)} is 5d away from ledger cand_1` }
  assert.equal(findingExplanation(unnamed), 'A linha sem identificador está a 5 dias do lançamento no livro.')
  assert.equal(findingExplanation(unnamed, { description: 'PIX R$ 1' }), 'A linha PIX R$ 1 está a 5 dias do lançamento no livro.')
})

test('a book with debit and credit columns is refused with the way out', () => {
  const said = 'reconciliation: the ledger file has debit and credit columns'
  assert.match(errorText({ code: 'RECON_UPLOAD_FAILED', detail: `${said}, whose sign ...` }), /Débito e Crédito.*coluna de valor com sinal/)
  assert.match(errorText({ code: 'RECON_UPLOAD_FAILED', detail: 'currency is required' }), /data e valor em cada linha/)
  assert.ok(readFileSync(new URL('../../reconciliation/model.go', import.meta.url), 'utf8').includes(said))
})

test('a book with a debit or credit indicator is refused with the way out', () => {
  const said = 'reconciliation: the ledger file marks its amounts as debit or credit'
  assert.match(errorText({ code: 'RECON_UPLOAD_FAILED', detail: `${said}, which ...` }), /D\/C.*coluna de valor com sinal.*Entrada ou Saída/)
  assert.ok(readFileSync(new URL('../../reconciliation/model.go', import.meta.url), 'utf8').includes(said))
})

test('a finding names the entry and never its internal identifier', () => {
  const entry = { internal_id: 'cand_1', reference: '', description: 'Venda loja 3' }
  const orphan = { explanation: 'ledger transaction  of 55.00 on 2026-01-05 has no statement line', internal_ids: ['cand_1'], ledger_entries: [entry] }
  assert.equal(findingExplanation(orphan), 'O lançamento Venda loja 3, de 55,00 em 05/01/2026, não aparece no extrato.')
  assert.equal(findingExplanation({ ...orphan, ledger_entries: undefined }), 'O lançamento sem identificação, de 55,00 em 05/01/2026, não aparece no extrato.')
  assert.equal(findingExplanation({ ...orphan, ledger_entries: [{ internal_id: 'cand_1', external_id: 'NF-4' }] }), 'O lançamento NF-4, de 55,00 em 05/01/2026, não aparece no extrato.')
  const unknown = { explanation: 'something new about cand_1', internal_ids: ['cand_1'], ledger_entries: [entry] }
  assert.equal(findingExplanation(unknown), 'something new about Venda loja 3')
})

test('the server still says what the translation expects', () => {
  const source = ['match.go', 'match_scoring.go', 'exceptions.go'].map((f) => readFileSync(new URL(`../../reconciliation/${f}`, import.meta.url), 'utf8')).join('\n')
  for (const format of [
    'amount %s matches exactly', 'amount differs by %s, within the %s tolerance', 'reference %q matches', 'reference %q is contained in %q',
    '%s apart', 'shares %s', 'another free candidate scored %d, within %d point(s)',
    'statement line %s of %s on %s has no ledger transaction inside the matching window',
    'ledger transaction %s of %s on %s has no statement line',
    'statement line %s of %s matches more than one ledger transaction equally well; the matcher chose %s but cannot justify it',
    'statement line %s differs from ledger %s by %s (statement %s, ledger %s)',
    'statement line %s is %s away from ledger %s',
  ]) assert.ok(source.includes(`"${format}"`), format)
})

test('a plan limit says what it is', () => {
  const said = (detail) => errorText({ code: 'BILL_PLAN_LIMIT', detail })
  assert.match(said('the plan of this account includes no more people: users: 2'), /até 2 pessoas/)
  assert.match(said('the plan of this account includes no more: connections: 1'), /um meio de pagamento conectado/)
  assert.match(said('the plan of this account includes no more: company_login: 0'), /plano Pro/)
  assert.match(said('the plan of this account includes no more: transactions: 20000'), /20\.000 transações/)
  assert.ok(said('something new'))
})

test('money is never a float', () => {
  assert.equal(money('-1234567890123456789.10'), '−R$ 1.234.567.890.123.456.789,10')
  assert.equal(money('0.00', 'USD'), 'US$ 0,00')
  assert.equal(decimal('-0.00'), '0,00')
  assert.equal(subtract('618.02', '-21.98'), '640.00')
  assert.equal(subtract('0.10', '0.30'), '-0.20')
  assert.equal(subtract('100', '0'), '100')
  assert.equal(subtract('x', '1'), null)
})

test('a statement day does not move with the time zone', () => {
  assert.equal(day('2026-04-14T00:00:00Z'), '14/04/2026')
  assert.equal(day('2026-04-13T21:00:00-03:00'), '14/04/2026')
  assert.equal(day('2026-04-14'), '14/04/2026')
  assert.equal(day(undefined), '')
  assert.equal(distance(-86400), '24 horas')
  assert.equal(distance(5 * 86400), '5 dias')
})

test('routes', () => {
  const route = parse('#/achados/run_1?x=1')
  assert.deepEqual([route.screen, route.id, route.params.get('x')], ['achados', 'run_1', '1'])
  assert.equal(parse('').screen, 'inicio')
  assert.equal(parse('#/achados/%E0%A4%A').id, '%E0%A4%A')
})

test('a plan stopped by a late payment says so, and not that the lines are over', () => {
  const late = errorText({ code: 'BILL_QUOTA_EXCEEDED', detail: 'lines unpaid: the lines over the plan wait for a late payment' })
  assert.match(late, /vencida/)
  assert.doesNotMatch(errorText({ code: 'BILL_QUOTA_EXCEEDED', detail: 'quota exhausted: 300 of 300 lines used in 2027-01; upgrade' }), /vencida/)
})

test('a PDF that was refused says why, with the place where it stops adding up', () => {
  const said = (detail, code = 'INGEST_FAILED') => errorText({ code, detail })
  assert.equal(said('pdf balance_mismatch: page 2, 2026-12-05: off by -1714.22; the file was refused whole'),
    'Os lançamentos que li neste PDF não fecham com o saldo impresso na página 2, em 05/12/2026: a diferença é de R$ 1.714,22. Para não arriscar um valor errado, nada foi aproveitado. Use OFX, CSV ou Excel.')
  for (const reason of ['invalid', 'password', 'pictures', 'too_large', 'no_movements', 'no_year', 'no_balance', 'unclear_line', 'missing_page', 'two_accounts', 'covered', 'ledger']) {
    assert.match(said(`pdf ${reason}: whatever the server says`), /PDF/, reason)
  }
  assert.doesNotMatch(said('no usable records: line 2'), /PDF/)
})
