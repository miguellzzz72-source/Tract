import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { menu, thumbs } from './ui/nav.js'

const session = (scopes, isOwner, billing = true) => ({ can: (s) => scopes.includes(s), isOwner, deployment: { billing_enabled: billing } })
const screens = (s) => menu(s).flatMap(([, items]) => items.map(([screen]) => screen))
const everything = session(['transactions:read', 'api-keys:read', 'billing:read', 'billing:write'], true)

test('the menu shows only what the person can open', () => {
  const reader = screens(session([], false))
  assert.ok(reader.includes('achados') && reader.includes('fontes'))
  for (const closed of ['livro', 'chaves', 'usuarios', 'atividade', 'plano', 'empresa']) assert.ok(!reader.includes(closed), closed)
  assert.ok(!menu(session([], false)).some(([name]) => name === 'Conta'), 'a group with nothing in it has no title')
  assert.ok(!screens(session(['billing:read', 'billing:write'], true, false)).includes('plano'))
})

test('the five at the thumb are in the menu too, and every screen has an icon', () => {
  const all = screens(everything)
  for (const [screen] of thumbs) assert.ok(all.includes(screen), screen)
  const icons = readFileSync(new URL('./ui/Icon.jsx', import.meta.url), 'utf8')
  for (const screen of [...all, 'conta']) assert.match(icons, new RegExp(`^  '?${screen}'?: 'M`, 'm'))
})
