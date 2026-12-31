// What a payment says on screen. The names of the server are English; these are not.

import { day, isZero, money, moment } from './format.js'

export const paymentStatuses = {
  paid: 'Pago',
  partially_refunded: 'Estornado em parte',
  refunded: 'Estornado',
  disputed: 'Contestado',
  charges_only: 'Só tarifas',
  pending: 'Aguardando pagamento',
  overdue: 'Vencido',
  receivable: 'A receber',
  failed: 'Recusado',
}

// These moved no money: there is nothing to look for in the book yet.
export const isOpen = ({ status }) => ['pending', 'overdue', 'receivable', 'failed'].includes(status)

// expected says when an open payment should be paid, or when its money should arrive.
export function expected({ status, due_at: due }) {
  if (!due || status === 'failed') return ''
  return `${{ overdue: 'venceu em', pending: 'vence em' }[status] || 'cai em'} ${day(due)}`
}

// asked is how fresh the answer about open payments is. The provider was asked then.
export const asked = ({ as_of: at }) => (at ? `Situação informada em ${moment(at)}.` : '')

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
