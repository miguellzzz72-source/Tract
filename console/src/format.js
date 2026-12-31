// Money arrives as an exact decimal string and stays one: a float would round it.

const symbols = { BRL: 'R$', USD: 'US$', EUR: '€' }

export function decimal(value) {
  const text = String(value ?? '').trim()
  const match = /^(-?)(\d+)(?:\.(\d+))?$/.exec(text)
  if (!match) return text
  const whole = match[2].replace(/\B(?=(\d{3})+(?!\d))/g, '.')
  const negative = match[1] && /[1-9]/.test(text)
  return `${negative ? '−' : ''}${whole}${match[3] ? `,${match[3]}` : ''}`
}

export function money(value, currency = 'BRL') {
  const text = decimal(value)
  const symbol = symbols[currency] || currency
  return text.startsWith('−') ? `−${symbol} ${text.slice(1)}` : `${symbol} ${text}`
}

export const cents = (value) => money(`${Math.trunc(value / 100)}.${String(Math.abs(value % 100)).padStart(2, '0')}`)

export const isZero = (value) => !/[1-9]/.test(String(value ?? ''))

// subtract works on the digits, for the ledger side of a pair (statement − difference).
export function subtract(a, b) {
  const parse = (v) => {
    const match = /^(-?)(\d+)(?:\.(\d+))?$/.exec(String(v ?? ''))
    return match ? { sign: match[1] ? -1n : 1n, whole: match[2], frac: match[3] || '' } : null
  }
  const x = parse(a)
  const y = parse(b)
  if (!x || !y) return null
  const places = Math.max(x.frac.length, y.frac.length)
  const units = (v) => v.sign * BigInt(v.whole + v.frac.padEnd(places, '0'))
  const result = units(x) - units(y)
  const digits = String(result < 0n ? -result : result).padStart(places + 1, '0')
  const cut = digits.length - places
  return `${result < 0n ? '-' : ''}${digits.slice(0, cut)}${places ? `.${digits.slice(cut)}` : ''}`
}

const count = new Intl.NumberFormat('pt-BR')
export const number = (value) => count.format(value || 0)

export const plural = (n, one, many) => `${number(n)} ${n === 1 ? one : many}`

// A statement line has a day, not an instant, stored at UTC midnight and sent in the
// server's zone. Reading it in any zone but UTC would show the day before.
const utcDay = new Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit', year: 'numeric', timeZone: 'UTC' })
export function day(value) {
  const at = new Date(value || NaN)
  return Number.isNaN(at.getTime()) ? '' : utcDay.format(at)
}

const stamp = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeStyle: 'short' })
const date = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short' })

function valid(value) {
  const at = new Date(value || NaN)
  // Go writes the year 1 for "never".
  return Number.isNaN(at.getTime()) || at.getUTCFullYear() < 2000 ? null : at
}

export const moment = (value) => (valid(value) ? stamp.format(valid(value)) : '')
export const localDate = (value) => (valid(value) ? date.format(valid(value)) : '')
// lastDay is the last whole day before something ends. A period that ends at midnight does
// not include the day that begins then.
export const lastDay = (value) => (valid(value) ? date.format(new Date(valid(value).getTime() - 1000)) : '')

export function distance(seconds) {
  const abs = Math.abs(seconds || 0)
  if (abs === 0) return 'mesma data'
  if (abs < 3600) return plural(Math.max(1, Math.round(abs / 60)), 'minuto', 'minutos')
  if (abs < 172800) return plural(Math.round(abs / 3600), 'hora', 'horas')
  return plural(Math.floor(abs / 86400), 'dia', 'dias')
}
