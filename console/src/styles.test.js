import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'

// Two parts of the app once had the same class name, and the style of one broke the other
// with nothing to say so. A class is styled on its own in one file only.
test('no class is styled on its own in two files', () => {
  const folder = new URL('./styles/', import.meta.url)
  const where = new Map()
  for (const file of readdirSync(folder)) {
    const css = readFileSync(new URL(file, folder), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')
    for (const [, selectors] of css.matchAll(/(?:^|[{};])\s*([^{}@;]+)\{/g)) {
      for (const selector of selectors.replace(/\([^)]*\)/g, '()').split(',')) {
        const name = /^\s*\.([\w-]+)\s*$/.exec(selector)?.[1]
        if (name) where.set(name, new Set(where.get(name)).add(file))
      }
    }
  }
  assert.ok(where.size > 100, 'the files were read')
  assert.deepEqual([...where].filter(([, files]) => files.size > 1).map(([name, files]) => `${name}: ${[...files].join(', ')}`), [])
})

// Beside another class, a name of one part also takes the style of the other.
test('the sides of a pair do not take the style of the two papers', () => {
  const used = ['Pair', 'Cases'].map((f) => readFileSync(new URL(`./ui/${f}.jsx`, import.meta.url), 'utf8')).join('')
  assert.doesNotMatch(used, /side (paper|carbon)|tone="paper"/)
})
