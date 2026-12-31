// What a case says on screen, apart from the words the server already wrote.

import { isZero, money } from './format.js'
import { MAX_SELECTED } from './selection.js'

// hasCases is false for a run from before cases were kept, and for one without findings.
export const hasCases = (summary) => summary.open + summary.decided > 0

// atStake is the money of a case. The two sides only both have some when the money went
// one way in the bank and the other in the book, and then neither explains the other.
export function atStake({ unrecorded, unconfirmed, currency }) {
  return [unrecorded, unconfirmed].filter((value) => !isZero(value)).map((value) => money(value, currency)).join(' e ')
}

// headline says how a run stands in one sentence.
export function headline({ open, offsetting }) {
  if (open === 0) return 'Nenhum caso aberto'
  if (offsetting) return 'O saldo bate. O dinheiro não.'
  return 'O dinheiro não bate'
}

// batches splits the findings of a case into what the server takes in one request.
export function batches(ids, size = MAX_SELECTED) {
  return Array.from({ length: Math.ceil(ids.length / size) }, (_, i) => ids.slice(i * size, (i + 1) * size))
}
