/** An amount as Tract takes it, without ever being a fraction. */
export interface Money {
  precise_amount: number | bigint
  precision: number
  currency: string
}

const usual: Record<string, number> = { JPY: 0, CLP: 0, PYG: 0, KRW: 0, VND: 0, ISK: 0, BHD: 3, KWD: 3, OMR: 3, TND: 3, JOD: 3 }

/**
 * money reads a decimal text and gives the fields of a transaction: `{ ...money('150.00', 'BRL') }`.
 * It takes a text because 0.1 + 0.2 is not 0.3 in a number.
 */
export function money(decimal: string, currency: string, places = usual[currency] ?? 2): Money {
  const match = /^(\d+)(?:\.(\d+))?$/.exec(decimal)
  if (!match) throw new TypeError(`"${decimal}" is not an amount. Write it as "1234.56"`)
  const fraction = match[2] ?? ''
  if (/[1-9]/.test(fraction.slice(places))) throw new RangeError(`${currency} has ${places} decimal places, and "${decimal}" has more`)
  const minor = BigInt(match[1]! + fraction.slice(0, places).padEnd(places, '0'))
  return { precise_amount: minor <= Number.MAX_SAFE_INTEGER ? Number(minor) : minor, precision: 10 ** places, currency }
}

/** plain writes minor units as a decimal text: plain(15000, 100) is "150.00". */
export function plain(minor: number | bigint, precision: number): string {
  const places = String(precision).length - 1
  const text = String(minor)
  const digits = text.replace('-', '').padStart(places + 1, '0')
  const cut = digits.length - places
  return `${text.startsWith('-') ? '-' : ''}${digits.slice(0, cut)}${places ? `.${digits.slice(cut)}` : ''}`
}
