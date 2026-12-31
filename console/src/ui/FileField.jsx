import { useRef, useState } from 'react'
import { amountFormats, formatProblem, needsFormat, sniffFile } from '../amounts.js'
import { Field, FilePick } from './parts.jsx'

const FILE_TYPES = '.csv,.txt,.tsv,.ofx,.qfx,.xlsx,.xls,.json'

// useFile keeps a chosen file and how it writes amounts, which it reads from the file when
// it can.
export function useFile(savedFormat = '') {
  const [file, setFile] = useState(null)
  const [format, setFormat] = useState('')
  const [sniffed, setSniffed] = useState(null)
  const picked = useRef(null)

  async function pick(next) {
    picked.current = next
    setFile(next)
    setSniffed(null)
    setFormat('')
    if (!next) return
    const found = await sniffFile(next)
    if (picked.current !== next) return
    setSniffed(found)
    setFormat(found?.format || savedFormat)
  }

  return {
    file, pick, format, setFormat, sniffed,
    problem: formatProblem(file, format, sniffed),
    // What the API needs to be told, or nothing for a file that says it itself.
    amountFormat: needsFormat(file) ? format : '',
  }
}

// FileField is the picker, and the question about amounts when the file leaves a doubt.
export function FileField({ label, hint, value, checked }) {
  const { file, pick, format, setFormat, sniffed, problem } = value
  return (
    <>
      <Field label={label} hint={hint} error={checked && !file && 'Escolha um arquivo.'}>
        <FilePick file={file} onPick={pick} accept={FILE_TYPES} />
      </Field>
      {needsFormat(file) && (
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
      )}
    </>
  )
}
