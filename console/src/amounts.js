// How a file writes its amounts. The server never guesses: 1.500 is fifteen hundred in
// one convention and one and a half in another, and the wrong one is accepted in
// silence. So the console looks at the file, proposes, and refuses a choice the file
// itself contradicts. A spreadsheet cannot be read here, so there the person chooses.

export const amountFormats = [
  ['br', '1.234,56 ou 150,00'],
  ['plain', '1234.56 ou 150.00'],
  ['us', '1,234.56'],
]

const shapes = [
  ['br', /^\d{1,3}(\.\d{3})*,\d{1,2}$|^\d+,\d{1,2}$|^\d{1,3}(\.\d{3}){2,}$/],
  ['us', /^\d{1,3}(,\d{3})+\.\d{1,2}$|^\d{1,3}(,\d{3}){2,}$/],
  ['plain', /^\d+\.\d{1,2}$/],
]

// cells splits one line of a delimited file, minding quotes.
function cells(line, delimiter) {
  const out = ['']
  let quoted = false
  for (const char of line) {
    if (char === '"') quoted = !quoted
    else if (char === delimiter && !quoted) out.push('')
    else out[out.length - 1] += char
  }
  return out
}

function values(text, isJson) {
  if (isJson) return [...text.matchAll(/:\s*"?(-?[\d.,]*\d)"?\s*(?=[,}\]\r\n])/g)].map((m) => m[1])
  const lines = text.split(/\r?\n/).filter((l) => l.trim()).slice(0, 500)
  const delimiter = [';', '\t', ','].map((d) => [d, lines.slice(0, 20).join('').split(d).length]).sort((a, b) => b[1] - a[1])[0][0]
  return lines.flatMap((line) => cells(line, delimiter))
}

// sniffAmounts returns { format, sample } when every amount in the text agrees on one
// convention, and null when they do not or there is nothing to tell by.
export function sniffAmounts(text, isJson = false) {
  const found = new Map()
  for (const value of values(text, isJson)) {
    const clean = value.trim().replace(/^[-+(]*\s*(R\$|US\$|\$|€)?\s*[-+]?/, '').replace(/[)-]$/, '').trim()
    const shape = shapes.find(([, pattern]) => pattern.test(clean))
    if (shape && !found.has(shape[0])) found.set(shape[0], clean)
  }
  // 150.00 is also how the thousands-with-comma convention writes a small amount.
  if (found.has('us')) found.delete('plain')
  if (found.size !== 1) return null
  const [[format, sample]] = found
  return { format, sample }
}

const extension = (file) => (/\.([a-z]+)$/i.exec(file.name)?.[1] || '').toLowerCase()

// OFX has its own convention, which the server knows, and the balances printed in a PDF
// prove how its amounts were read.
export const needsFormat = (file) => Boolean(file) && !['ofx', 'qfx', 'pdf'].includes(extension(file))

export async function sniffFile(file) {
  const kind = extension(file)
  if (!['csv', 'txt', 'tsv', 'json'].includes(kind)) return null
  try {
    // Amounts are ASCII, so an old bank encoding does not matter here.
    return sniffAmounts(await file.slice(0, 256 * 1024).text(), kind === 'json')
  } catch {
    return null
  }
}

// formatProblem says why a choice cannot go ahead, or nothing.
export function formatProblem(file, format, sniffed) {
  if (!needsFormat(file)) return ''
  if (!format) return 'Escolha como os valores aparecem no arquivo.'
  const agrees = !sniffed || sniffed.format === format || (sniffed.format === 'plain' && format === 'us')
  return agrees ? '' : `No arquivo há valores como ${sniffed.sample}. Escolha o formato que combina com eles.`
}
