// The account's own ledger, in words and in money.

import { money } from './format.js'

export const statuses = {
  APPLIED: 'Feita', INFLIGHT: 'Reservada', VOID: 'Reserva cancelada', REJECTED: 'Recusada', QUEUED: 'Na fila', SCHEDULED: 'Agendada',
}

// decimals is how many places a precision has: 100 is two.
export const decimals = (precision) => Math.max(0, Math.round(Math.log10(precision || 100)))

// amount writes a transaction's value.
export const amount = (t) => money(Number(t.amount || 0).toFixed(decimals(t.precision)), t.currency)

// balance writes what is kept in minor units, as cents are.
export function balance(units, precision, currency) {
  const places = decimals(precision)
  const text = String(units ?? 0)
  const negative = text.startsWith('-')
  const digits = text.replace('-', '').padStart(places + 1, '0')
  const cut = digits.length - places
  return money(`${negative ? '-' : ''}${digits.slice(0, cut)}${places ? `.${digits.slice(cut)}` : ''}`, currency)
}

// precisions says how each currency was used last. A balance does not keep it.
export function precisions(transactions) {
  const found = {}
  for (const t of transactions) found[t.currency] ??= t.precision
  return found
}

// placeName is a balance as a person calls it. One without a name goes by the end of its id.
export function placeName(id, balances = []) {
  if (!id) return 'Vários saldos'
  if (id.startsWith('@')) return id.slice(1)
  const known = balances.find((b) => b.balance_id === id)
  return known?.indicator ? known.indicator.slice(1) : `Saldo ${id.slice(-6)}`
}

// place is what somebody typed as where money leaves or enters: a name, or an id.
export function place(typed) {
  const text = typed.trim()
  if (/^(bln_|@)/.test(text)) return text
  return `@${text.toLowerCase().normalize('NFD').replace(/\p{Diacritic}/gu, '').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')}`
}

// parseAmount reads 1.234,56 and also 1234.56. It answers null when the text is not money.
export function parseAmount(typed) {
  const text = typed.replace(/[R$\s]/g, '')
  const plain = text.includes(',') ? text.replace(/\./g, '').replace(',', '.') : text
  if (!/^\d+(\.\d{1,2})?$/.test(plain) || (!text.includes(',') && /^\d{1,3}(\.\d{3})+$/.test(text))) {
    return /^\d{1,3}(\.\d{3})+$/.test(text) ? Number(text.replace(/\./g, '')) : null
  }
  return Number(plain) > 0 ? Number(plain) : null
}

// refundable leaves out what gave money back already, and what was given back.
export const refundable = (t, list) => t.status === 'APPLIED' && !t.reference.endsWith('_refund')
  && !list.some((x) => x.reference === `${t.transaction_id}_refund`)

// settled says whether a reservation was already confirmed or given up, as far as this list shows.
export const settled = (t, list) => list.some((x) => x.parent_transaction === t.transaction_id && ['APPLIED', 'VOID'].includes(x.status))
