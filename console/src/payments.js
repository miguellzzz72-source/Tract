// What a payment says on screen. The names of the server are English; these are not.

import { isZero, money } from './format.js'

export const paymentStatuses = {
  paid: 'Pago',
  partially_refunded: 'Estornado em parte',
  refunded: 'Estornado',
  disputed: 'Contestado',
  charges_only: 'Só tarifas',
}

export const movements = {
  payment: 'Pagamento', fee: 'Taxa', refund: 'Estorno', dispute: 'Contestação', payout: 'Saque', other: 'Outro',
}

export const bookStates = {
  recorded: 'No livro', review: 'Conferir no livro', missing: 'Falta no livro', unchecked: 'Ainda não comparado',
}

const methods = {
  pix: 'Pix', boleto: 'Boleto', credit_card: 'Cartão de crédito', debit_card: 'Cartão de débito', card: 'Cartão', balance: 'Saldo na conta',
}

// A method no provider documents is shown as it came.
export const methodName = (method) => methods[method] || method || ''

// kept says what is left of a payment, or what it ended up costing.
export function kept({ gross, net, currency }) {
  if (net === gross) return 'sem descontos'
  return net.startsWith('-') ? `custou ${money(net.slice(1), currency)}` : `ficam ${money(net, currency)}`
}

// inOrder puts the payment before what was taken out of it on the same day.
export const inOrder = (lines) => [...lines].sort((a, b) =>
  new Date(a.occurred_at) - new Date(b.occurred_at) || (b.movement === 'payment') - (a.movement === 'payment'))

// share is what part of a whole an amount is, like "1,9%". It works on the digits, and
// rounds down, so it never says that more was charged than was.
export function share(part, whole) {
  const digits = (v) => {
    const match = /^(\d+)(?:\.(\d+))?$/.exec(String(v ?? ''))
    return match && { units: match[1] + (match[2] || ''), places: (match[2] || '').length }
  }
  const [a, b] = [digits(part), digits(whole)]
  if (!a || !b || isZero(whole)) return ''
  const places = Math.max(a.places, b.places)
  const units = (v) => BigInt(v.units.padEnd(v.units.length + places - v.places, '0'))
  const tenths = String((units(a) * 1000n) / units(b)).padStart(2, '0')
  return `${tenths.slice(0, -1)},${tenths.slice(-1)}%`
}

// period turns a choice into the first day to ask for, in the person's own calendar.
export function firstDay(days, today = new Date()) {
  if (!days) return ''
  const at = new Date(today.getFullYear(), today.getMonth(), today.getDate() - days + 1)
  const two = (n) => String(n).padStart(2, '0')
  return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}`
}
