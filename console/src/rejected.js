// The lines of a file that could not be read: where each one is and why, in Portuguese.
// Like texts.js, a reason it does not know is shown as it came.

const EXPECTED = { amount: 'valor', date: 'data' }

const reasons = [
  [/^empty amount: (?:amount|TRNAMT) is required$/, () => 'O valor está em branco'],
  [/^empty amount$/, () => 'O valor está em branco'],
  [/^empty amount: credit and debit are both empty or zero$/, () => 'O crédito e o débito estão em branco ou zerados'],
  [/^empty amount: (?:date|DTPOSTED) is (?:required|empty)$/, () => 'A data está em branco'],
  [/^empty amount: (".*") is not a recognised date$/, (m) => `${m[1]} não é uma data reconhecida`],
  [/^amount is not a number: (".*")$/, (m) => `O valor ${m[1]} não é um número`],
  [/^amount carries more than one sign: (".*")$/, (m) => `O valor ${m[1]} tem mais de um sinal`],
  [/^amount carries more than one sign: credit (".*") and debit (".*") are both filled$/, (m) => `O crédito ${m[1]} e o débito ${m[2]} estão preenchidos na mesma linha`],
  [/^amount carries more than one sign: credit (".*") is negative$/, (m) => `O crédito ${m[1]} é negativo`],
  [/^amount carries more than one sign: direction (".*") contradicts the credit or debit column$/, (m) => `O tipo ${m[1]} contradiz a coluna em que o valor está`],
  [/^amount has more decimals than the precision allows: (".*") with precision \d+$/, (m) => `O valor ${m[1]} tem casas decimais demais`],
  [/^amount exceeds the representable range: (".*")$/, (m) => `O valor ${m[1]} é grande demais`],
  [/^unknown amount format: (".*") has an unbalanced parenthesis$/, (m) => `O valor ${m[1]} abre ou fecha um parêntese sem o par`],
  [/^amount (".*") contradicts amount_format \S+ \(expected a value like (.+)\)$/,
    (m) => `O valor ${m[1]} não segue o formato escolhido, como ${m[2].replace(' or ', ' ou ').replace(', with no thousands separator', ', sem separador de milhar')}`],
  [/^required column "(amount|date)" not found$/, (m) => `O arquivo não tem uma coluna de ${EXPECTED[m[1]]}`],
  [/^not an object$/, () => 'Não é um registro'],
]

const places = [
  [/^row (\d+): (.*)$/s, (m) => `Linha ${m[1]}`],
  // The server counts items from zero.
  [/^item (\d+): (.*)$/s, (m) => `Item ${Number(m[1]) + 1}`],
  [/^transaction (\S+): (.*)$/s, (m) => `Transação ${m[1]}`],
  [/^payment (\S+): (.*)$/s, (m) => `Pagamento ${m[1]}`],
  [/^(?:payable|transfer) (\S+): (.*)$/s, (m) => `Movimento ${m[1]}`],
]

function explain(text) {
  const reason = text.replace(/^reconciliation: /, '')
  for (const [pattern, render] of reasons) {
    const match = pattern.exec(reason)
    if (match) return render(match)
  }
  return reason
}

// rejectedLine reads a line of an ingest, or a sentence of the import of the book.
export function rejectedLine(line) {
  const { row, reason } = typeof line === 'string' ? { reason: line } : line
  if (row) return { where: `Linha ${row}`, why: explain(reason) }
  for (const [pattern, name] of places) {
    const match = pattern.exec(reason)
    if (match) return { where: name(match), why: explain(match[2]) }
  }
  return { where: '', why: explain(reason) }
}

// Ingests from before the server kept the list only have a summary of the first ones.
function summary(ingest) {
  const match = /^(?:no usable records: )?(\d+) row\(s\) rejected: (.*)$/s.exec(ingest.error || '')
  if (!match) return { count: 0, lines: [] }
  const lines = match[2].split(/; (?=(?:row|item|transaction|payment|payable|transfer) \S+|and \d+ more$)/)
  return { count: Number(match[1]), lines: lines.filter((l) => !/^and \d+ more$/.test(l)) }
}

export const rejectedCount = (ingest) => ingest.rejected_count || summary(ingest).count

export const rejectedLines = (ingest) => (ingest.rejected?.length ? ingest.rejected : summary(ingest).lines).map(rejectedLine)
