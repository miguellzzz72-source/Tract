import assert from 'node:assert/strict'
import test from 'node:test'
import { passwordProblem } from './password.js'

test('a short password is told how short it is', () => {
  assert.equal(passwordProblem(''), 'Escolha uma senha de pelo menos 12 caracteres.')
  assert.equal(passwordProblem('dez letras'), 'Senha curta: tem 10 de 12 caracteres.')
  assert.equal(passwordProblem('doze letras!'), '')
  assert.match(passwordProblem('é'.repeat(40)), /72/)
})
