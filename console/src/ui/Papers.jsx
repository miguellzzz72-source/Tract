import { useId, useState } from 'react'
import { amountFormats, needsFormat } from '../amounts.js'
import { FormatField } from './FileField.jsx'
import { FilePick } from './parts.jsx'

export const FILE_TYPES = '.csv,.txt,.tsv,.ofx,.qfx,.xlsx,.xls,.json'

// Papers holds the two files side by side. While they are compared, the seam between them
// fills as the steps go by.
export function Papers({ progress, children }) {
  return (
    <div className={`papers${progress ? ' busy' : ''}`}>
      {children}
      <span className="seam" style={{ '--done': progress }} aria-hidden="true" />
    </div>
  )
}

// Amounts asks how the file writes its amounts only when the file leaves a doubt.
function Amounts({ value, checked }) {
  const [changing, setChanging] = useState(false)
  if (changing || !value.sniffed || value.problem) return <FormatField value={value} checked={checked} />
  return (
    <p className="paper-format">
      Valores lidos como {amountFormats.find(([key]) => key === value.format)[1].split(' ou ')[0]}.
      <button type="button" className="text" onClick={() => setChanging(true)}>Mudar</button>
    </p>
  )
}

// Paper is one side: a place to put a file, and then the first lines of it.
export function Paper({ side, title, hint, value, checked, aside }) {
  const id = useId()
  const [replacing, setReplacing] = useState(0)
  const { file, pick, rows, problem } = value
  const missing = checked && !file
  return (
    <section className={`paper ${side}`} aria-labelledby={`${id}-title`}>
      <header>
        <h2 id={`${id}-title`}>{title}</h2>
        {file && <button type="button" className="text" onClick={() => { pick(null); setReplacing(replacing + 1) }}>Trocar</button>}
      </header>
      {file ? (
        <div className="paper-file">
          <p className="paper-name">{file.name}</p>
          {rows.length > 0 && (
            <ul aria-label="Primeiras linhas do arquivo">
              {rows.map((r, i) => <li key={i}><span>{r.date}</span><span>{r.text}</span><b>{r.amount}</b></li>)}
            </ul>
          )}
          {needsFormat(file) && <Amounts value={value} checked={checked} />}
        </div>
      ) : (
        <>
          <FilePick key={replacing} file={null} onPick={pick} accept={FILE_TYPES} aria-labelledby={`${id}-title`}
            aria-describedby={`${id}-hint${missing ? ` ${id}-error` : ''}`} aria-invalid={missing || undefined} />
          {missing && <p id={`${id}-error`} className="field-error">Escolha um arquivo.</p>}
          <p id={`${id}-hint`} className="hint">{hint}</p>
          {aside}
        </>
      )}
      {file && problem && !needsFormat(file) && <p className="field-error">{problem}</p>}
    </section>
  )
}
