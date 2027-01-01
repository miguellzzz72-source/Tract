import assert from 'node:assert/strict'
import { createHmac } from 'node:crypto'
import { createServer } from 'node:http'
import test from 'node:test'
import { Tract, TractError, money, plain, verifyEvent, verifyWebhook } from '../dist/index.js'

// serve answers each request with the next of the answers, and keeps what was asked.
async function serve(t, ...answers) {
  const asked = []
  const server = createServer((req, res) => {
    const chunks = []
    req.on('data', (c) => chunks.push(c))
    req.on('end', () => {
      asked.push({ method: req.method, url: req.url, headers: req.headers, body: Buffer.concat(chunks).toString() })
      const answer = answers.length > 1 ? answers.shift() : answers[0]
      if (answer === 'drop') return req.socket.destroy()
      const [status, body, headers = {}] = answer
      res.writeHead(status, headers).end(typeof body === 'string' ? body : JSON.stringify(body))
    })
  })
  await new Promise((done) => server.listen(0, '127.0.0.1', done))
  t.after(() => server.close())
  return { asked, tract: new Tract({ apiKey: 'segredo', baseUrl: `http://127.0.0.1:${server.address().port}/` }) }
}
const sale = { ...money('150.00', 'BRL'), source: '@a', destination: '@b', reference: 'r1', description: 'x' }
const refused = (status, code) => [status, { error: 'no', error_detail: { code, message: 'no' } }]

test('a transaction whose answer was lost is not made twice', async (t) => {
  const { asked, tract } = await serve(t, 'drop', refused(409, 'TXN_DUPLICATE_REFERENCE'), [200, { transaction_id: 'txn_1', reference: 'r1' }])
  assert.equal((await tract.transactions.create(sale)).transaction_id, 'txn_1')
  assert.deepEqual(asked.map((a) => `${a.method} ${a.url}`), ['POST /transactions', 'POST /transactions', 'GET /transactions/reference/r1'])
  assert.equal(asked[0].headers['x-tract-key'], 'segredo')
})

test('a reference used before is an error', async (t) => {
  const { asked, tract } = await serve(t, refused(409, 'TXN_DUPLICATE_REFERENCE'))
  await assert.rejects(tract.transactions.create(sale), (e) => e instanceof TractError && e.code === 'TXN_DUPLICATE_REFERENCE' && e.status === 409)
  assert.equal(asked.length, 1)
})

test('only what is safe is tried again', async (t) => {
  const broken = await serve(t, 'drop')
  await assert.rejects(broken.tract.transactions.refund('txn_1', {}), { code: 'NETWORK' })
  assert.equal(broken.asked.length, 1, 'a refund may have gone through')
  const busy = await serve(t, [503, 'down'], [201, { transaction_id: 'txn_2' }])
  assert.equal((await busy.tract.transactions.refund('txn_1', {})).transaction_id, 'txn_2')
  const reading = await serve(t, [502, '<html>'], [200, { ledger_id: 'ldg_1' }])
  assert.equal((await reading.tract.ledgers.get('ldg_1')).ledger_id, 'ldg_1')
})

test('lists go on until a page comes short', async (t) => {
  const { asked, tract } = await serve(t, [200, [{ transaction_id: '1' }, { transaction_id: '2' }]], [200, [{ transaction_id: '3' }]])
  const ids = []
  for await (const x of tract.transactions.listAll({ limit: 2, status_eq: 'APPLIED' })) ids.push(x.transaction_id)
  assert.deepEqual(ids, ['1', '2', '3'])
  assert.equal(asked[1].url, '/transactions?limit=2&status_eq=APPLIED&offset=2')
})

test('money keeps every digit, both ways', async (t) => {
  assert.deepEqual(money('1234.5', 'BRL'), { precise_amount: 123450, precision: 100, currency: 'BRL' })
  assert.equal(money('90071992547409931.23', 'BRL').precise_amount, 9007199254740993123n)
  assert.equal(money('10.0', 'JPY').precise_amount, 10)
  for (const bad of ['1,50', '-1', '1.', '', 'abc', '1e3']) assert.throws(() => money(bad, 'BRL'), TypeError, bad)
  assert.throws(() => money('1.234', 'BRL'), RangeError)
  assert.equal(plain(-5, 100), '-0.05')
  assert.equal(plain(9007199254740993123n, 100), '90071992547409931.23')
  const { asked, tract } = await serve(t, [201, '{"transaction_id":"t","precise_amount":9007199254740993123}'])
  const made = await tract.transactions.create({ ...sale, ...money('90071992547409931.23', 'BRL') })
  assert.match(asked[0].body, /"precise_amount":9007199254740993123[,}]/)
  if (Number(process.versions.node.split('.')[0]) >= 22) assert.equal(made.precise_amount, 9007199254740993123n)
})

test('files go as a form', async (t) => {
  const { asked, tract } = await serve(t, [201, { imported: 1 }])
  await tract.book.upload({ name: 'vendas.csv', data: 'data;valor' }, { currency: 'BRL', precision: 100 })
  assert.match(asked[0].headers['content-type'], /^multipart\/form-data/)
  for (const part of ['name="currency"', 'filename="vendas.csv"', 'data;valor']) assert.ok(asked[0].body.includes(part), part)
})

test('an id cannot reach another address', async (t) => {
  const { asked, tract } = await serve(t, [200, {}])
  await tract.ledgers.get('../api-keys?x=1')
  assert.equal(asked[0].url, '/ledgers/..%2Fapi-keys%3Fx%3D1')
  assert.throws(() => tract.ledgers.get(''), TypeError)
  assert.throws(() => tract.ledgers.get('..'), TypeError)
})

test('the key only travels safely, and only to Tract', async (t) => {
  assert.throws(() => new Tract({ apiKey: 'k', baseUrl: 'http://example.com' }), /not HTTPS/)
  assert.throws(() => new Tract({ apiKey: '' }), /API key/)
  const { tract } = await serve(t, [302, '', { Location: 'https://example.com/' }])
  await assert.rejects(tract.ledgers.list({}, { maxRetries: 0 }), { code: 'NETWORK' })
  assert.doesNotMatch(JSON.stringify(tract), /segredo/)
})

test('a stopped request stops', async (t) => {
  const { tract } = await serve(t, 'drop')
  const stop = new AbortController()
  setTimeout(() => stop.abort(new Error('chega')), 50)
  await assert.rejects(tract.ledgers.list({}, { signal: stop.signal, maxRetries: 50 }), /chega/)
})

test('a notice is believed only when it is signed and recent', async () => {
  const at = String(Math.floor(Date.now() / 1000))
  const sign = (payload, time = at) => createHmac('sha256', 'chave').update(`${time}.${payload}`).digest('hex')
  const check = (more) => verifyWebhook({ payload: '{"a":1}', signature: sign('{"a":1}'), timestamp: at, secret: 'chave', ...more })
  assert.equal(await check(), true)
  assert.equal(await check({ payload: '{"a":2}' }), false)
  assert.equal(await check({ secret: 'outra' }), false)
  assert.equal(await check({ signature: null }), false)
  const old = String(Number(at) - 600)
  assert.equal(await check({ timestamp: old, signature: sign('{"a":1}', old) }), false)
  await assert.rejects(check({ secret: '' }), TypeError)
})

test('an event is believed only when it is signed and recent', async () => {
  // The example of standardwebhooks.com, which is old on purpose.
  const example = { id: 'msg_p5jXN8AQM9LWM0D4loKWxJek', timestamp: '1614265330', payload: '{"test": 2432232314}', signature: 'v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=', secret: 'whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw' }
  const check = (more) => verifyEvent({ ...example, toleranceSeconds: 1e12, ...more })
  assert.equal(await check(), true)
  assert.equal(await check({ signature: 'v1,AAAA v2,x ' + example.signature }), true)
  assert.equal(await check({ toleranceSeconds: undefined }), false)
  for (const wrong of [{ payload: '{}' }, { id: 'msg_x' }, { id: null }, { timestamp: '1614265331' }, { signature: null }, { signature: 'v1,x' }, { secret: 'whsec_AAAA' }]) {
    assert.equal(await check(wrong), false)
  }
  await assert.rejects(check({ secret: 'chave' }), TypeError)
})
