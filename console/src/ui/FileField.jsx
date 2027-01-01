import { useRef, useState } from 'react'
import { amountFormats, formatProblem, needsFormat, sniffFile } from '../amounts.js'
import { peekFile } from '../peek.js'
import { Field, FilePick } from './parts.jsx'

// A statement may come in PDF, because the bank's balances in it prove that it was read right.
// A book has none, so it may not.
export const BOOK_TYPES = '.csv,.txt,.tsv,.ofx,.qfx,.xlsx,.xls,.json'
export const STATEMENT_TYPES = `.pdf,${BOOK_TYPES}`

// useFile keeps a chosen file and how it writes amounts, which it reads from the file when
// it can.
export function useFile(savedFormat = '') {
  const [file, setFile] = useState(null)
  const [format, setFormat] = useState('')
  const [sniffed, setSniffed] = useState(null)
  const [rows, setRows] = useState([])
  const picked = useRef(null)

  async function pick(next) {
    picked.current = next
    setFile(next)
    setSniffed(null)
    setRows([])
    setFormat('')
    if (!next) return
    const [found, first] = await Promise.all([sniffFile(next), peekFile(next)])
    if (picked.current !== next) return
    setSniffed(found)
    setRows(first)
    setFormat(found?.format || savedFormat)
  }

  return {
    file, pick, rows, format, setFormat, sniffed,
    problem: formatProblem(file, format, sniffed),
    // What the API needs to be told, or nothing for a file that says it itself.
    amountFormat: needsFormat(file) ? format : '',
  }
}

// FileField is the picker, and the question about amounts when the file leaves a doubt.
export function FileField({ label, hint, value, checked, accept = STATEMENT_TYPES }) {
  const { file, pick } = value
  return (
    <>
      <Field label={label} hint={hint} error={checked && !file && 'Escolha um arquivo.'}>
        <FilePick file={file} onPick={pick} accept={accept} />
      </Field>
      {needsFormat(file) && <FormatField value={value} checked={checked} />}
    </>
  )
}

// FormatField asks how the file writes its amounts, and says how it was guessed.
export function FormatField({ value, checked }) {
  const { format, setFormat, sniffed, problem } = value
  return (
    <Field
      label="Como os valores aparecem no arquivo"
      hint={sniffed ? `Reconhecido por valores como ${sniffed.sample}.` : 'Confira no arquivo. A escolha errada multiplica os valores por cem.'}
      error={(checked || sniffed) && problem}
    >
      <select value={format} onChange={(e) => setFormat(e.target.value)}>
        <option value="" disabled>Escolha</option>
        {amountFormats.map(([key, text]) => <option key={key} value={key}>{text}</option>)}
      </select>
    </Field>
  )
}
