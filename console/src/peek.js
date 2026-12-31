// The first lines of a chosen file, so that a person sees it is the right one before sending
// it. It is a courtesy: the server reads the file again, and a file this cannot read is not
// a wrong file.

const LINES = 4
const DATE = /^\d{1,4}[/.-]\d{1,2}([/.-]\d{1,4})?/
const AMOUNT = /^[-+(]*\s*(R\$|US\$|\$|€)?\s*[-+]?\s*\d[\d.,]*\)?$/

function split(line, delimiter) {
  const out = ['']
  let quoted = false
  for (const char of line) {
    if (char === '"') quoted = !quoted
    else if (char === delimiter && !quoted) out.push('')
    else out[out.length - 1] += char
  }
  return out.map((cell) => cell.trim())
}

// A line of a statement has a day and an amount. The rest of it is what it says.
function readRow(cells) {
  const day = cells.findIndex((c) => DATE.test(c))
  if (day < 0) return null
  const amounts = cells.map((c, i) => (i !== day && AMOUNT.test(c) && /[.,]\d{1,2}\)?$/.test(c) ? i : -1)).filter((i) => i >= 0)
  if (!amounts.length) return null
  const amount = amounts[0]
  const text = cells.filter((c, i) => c && i !== day && !amounts.includes(i) && !DATE.test(c)).join(' ')
  return { date: cells[day].slice(0, 10), text, amount: cells[amount] }
}

const tag = (block, name) => new RegExp(`<${name}>([^<\\r\\n]*)`, 'i').exec(block)?.[1].trim() || ''

function readOFX(text) {
  return text.split(/<STMTTRN>/i).slice(1, LINES + 1).map((block) => {
    const day = /^(\d{4})(\d{2})(\d{2})/.exec(tag(block, 'DTPOSTED'))
    const amount = tag(block, 'TRNAMT')
    return day && amount && { date: `${day[3]}/${day[2]}/${day[1]}`, text: tag(block, 'MEMO') || tag(block, 'NAME'), amount }
  }).filter(Boolean)
}

export function firstLines(text, isOFX = false) {
  if (isOFX) return readOFX(text)
  const lines = text.replace(/^\ufeff/, '').split(/\r?\n/).filter((l) => l.trim()).slice(0, 60)
  const [delimiter] = [';', '\t', ','].map((d) => [d, lines.join('').split(d).length]).sort((a, b) => b[1] - a[1])[0]
  return lines.map((line) => readRow(split(line, delimiter))).filter(Boolean).slice(0, LINES)
}

export async function peekFile(file) {
  const kind = (/\.([a-z]+)$/i.exec(file.name)?.[1] || '').toLowerCase()
  if (!['csv', 'txt', 'tsv', 'ofx', 'qfx'].includes(kind)) return []
  try {
    const bytes = await file.slice(0, 64 * 1024).arrayBuffer()
    let text = new TextDecoder('utf-8').decode(bytes)
    // Older banks still write Windows-1252, where an accent is not valid UTF-8.
    if (text.slice(0, -4).includes('\ufffd')) text = new TextDecoder('windows-1252').decode(bytes)
    return firstLines(text, kind === 'ofx' || kind === 'qfx')
  } catch {
    return []
  }
}
