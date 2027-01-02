import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { bytesOf, found, nameOf, support } from './notices.js'

const iphone = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1'
const android = 'Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 Chrome/130.0.0.0 Mobile Safari/537.36'
const all = { serviceWorker: true, pushManager: true, notification: 'default', standalone: false }

test('an iPhone has to put the app on the home screen first', () => {
  assert.equal(support({ agent: iphone, serviceWorker: true, pushManager: false, notification: false, standalone: false }), 'install')
  assert.equal(support({ agent: iphone, ...all, standalone: true }), 'yes')
  assert.equal(support({ agent: android, ...all }), 'yes')
  assert.equal(support({ agent: android, ...all, notification: 'denied' }), 'denied')
  assert.equal(support({ agent: android, ...all, pushManager: false }), 'no')
})

test('a browser is called what people call it', () => {
  assert.equal(nameOf(iphone), 'Safari no iPhone')
  assert.equal(nameOf(android), 'Chrome no Android')
  assert.equal(nameOf('Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/130.0 Safari/537.36 Edg/130.0'), 'Edge no Windows')
  assert.equal(nameOf(''), 'Navegador')
})

test('the key of the server becomes the 65 bytes of a point', () => {
  const bytes = bytesOf('BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4')
  assert.equal(bytes.length, 65)
  assert.equal(bytes[0], 4)
})

test('the money found says how it is going', () => {
  const how = { money: (amount, currency) => `${currency} ${amount}`, date: () => '12/12' }
  const sum = (cases, amount) => ({ cases, money: cases ? [{ amount, currency: 'BRL' }] : [] })
  assert.equal(found({ found: sum(0), settled: sum(0) }, how), null)
  assert.deepEqual(found({ found: sum(3, '420.00'), settled: sum(1, '180.10'), since: 'x' }, how), { amount: 'BRL 420.00', text: 'em 3 casos, 1 resolvido', since: '12/12' })
  assert.equal(found({ found: sum(1, '5.00'), settled: sum(0) }, how).text, 'em 1 caso, nenhum resolvido ainda')
  assert.equal(found({ found: sum(2, '5.00'), settled: sum(2, '5.00') }, how).text, 'em 2 casos, todos resolvidos')
})

test('what a phone asks for is there', () => {
  const at = (name) => new URL(`../public/${name}`, import.meta.url)
  const manifest = JSON.parse(readFileSync(at('manifest.json'), 'utf8'))
  const worker = readFileSync(at('sw.js'), 'utf8')
  const files = [...manifest.icons.map((i) => i.src), ...[...worker.matchAll(/'([\w-]+\.png)'/g)].map((m) => m[1]), 'icone-apple.png']
  for (const file of files) assert.equal(readFileSync(at(file)).subarray(1, 4).toString(), 'PNG', file)
  assert.match(readFileSync(new URL('../index.html', import.meta.url), 'utf8'), /rel="manifest"[^>]*manifest\.json[\s\S]*apple-touch-icon/)
})
