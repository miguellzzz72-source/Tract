import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { keep, kept, reads, takeKept } from './assistants.js'

const storage = () => {
  const all = new Map()
  return { getItem: (k) => all.get(k) ?? null, setItem: (k, v) => all.set(k, v), removeItem: (k) => all.delete(k) }
}

test('the request waits for somebody to sign in, and not for long', () => {
  const tab = storage()
  assert.equal(kept(tab), null)
  const asked = { client_id: 'https://claude.ai/x?', state: 'a&b=c', resource: 'https://t/mcp' }
  keep(asked, tab, 0)
  assert.deepEqual(kept(tab, 1000), asked)
  assert.equal(kept(tab, 16 * 60 * 1000), null)
  takeKept(tab)
  assert.equal(kept(tab, 1000), null)
  tab.setItem('tract-assistente', '{"search":5,"until":9e99}')
  assert.equal(kept(tab), null)
})

test('the page promises only what the person has', () => {
  assert.ok(reads(() => true).some(([text]) => text.includes('livro')))
  assert.ok(!reads(() => false).some(([text]) => text.includes('livro')))
})

test('the server sends people to the screen that asks', () => {
  const server = readFileSync(new URL('../../api/assistant.go', import.meta.url), 'utf8')
  const screen = readFileSync(new URL('./screens/Assistants.jsx', import.meta.url), 'utf8')
  const [, name] = screen.match(/AUTHORIZE = '([a-z]+)'/)
  assert.ok(server.includes(`/app/#/${name}?`))
})
