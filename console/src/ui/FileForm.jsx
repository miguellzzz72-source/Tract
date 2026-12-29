import { useRef, useState } from 'react'
import { amountFormats, formatProblem, needsFormat, sniffFile } from '../amounts.js'
import { Button, Field, FilePick } from './parts.jsx'

const FILE_TYPES = '.csv,.txt,.tsv,.ofx,.qfx,.xlsx,.xls,.json'

// FileForm asks for a file and for how it writes amounts, which it reads from the file
// when it can. accept adds types to those every form takes. onSend gets both and answers whether it worked.
export function FileForm({ label, hint, submit, busyLabel, kind = 'solid', savedFormat = '', accept = '', busy, onSend, children }) {
  const [file, setFile] = useState(null)
  const [format, setFormat] = useState('')
  const [sniffed, setSniffed] = useState(null)
  const [checked, setChecked] = useState(false)
  const picked = useRef(null)

  async function pick(next) {
    picked.current = next
    setFile(next)
    setSniffed(null)
    setChecked(false)
    setFormat('')
    if (!next) return
    const found = await sniffFile(next)
    if (picked.current !== next) return
    setSniffed(found)
    setFormat(found?.format || savedFormat)
  }

  const problem = formatProblem(file, format, sniffed)

  async function send(e) {
    e.preventDefault()
    setChecked(true)
    if (file && !problem && await onSend(file, needsFormat(file) ? format : '')) pick(null)
  }

  return (
    <form className="form" onSubmit={send}>
      <Field label={label} hint={hint} error={checked && !file && 'Escolha um arquivo.'}>
        <FilePick file={file} onPick={pick} accept={FILE_TYPES + accept} />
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
      {children}
      <Button type="submit" kind={kind} busy={busy} busyLabel={busyLabel}>{submit}</Button>
    </form>
  )
}
