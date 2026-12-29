import { useState } from 'react'
import { recon } from '../api.js'
import { plural } from '../format.js'
import { useSession } from '../session.jsx'
import { useAction } from '../ui/hooks.js'
import { BookWarning } from '../ui/Shell.jsx'
import { FileForm } from '../ui/FileForm.jsx'
import { Failure, Field, Notice, Section } from '../ui/parts.jsx'

const FLAG = 'tract.console.livro'

// The API has no way to ask whether a book was imported, so this browser remembers. It
// only ticks a step on the home screen; a pass that found entries ticks it for everybody.
export const bookWasImported = () => {
  try {
    return localStorage.getItem(FLAG) === '1'
  } catch {
    return false
  }
}

function rememberImport() {
  try {
    localStorage.setItem(FLAG, '1')
  } catch {
    // Private windows may refuse storage. Nothing depends on it.
  }
}

export function Book() {
  const { canWrite } = useSession()
  const [currency, setCurrency] = useState('BRL')
  const [result, setResult] = useState(null)
  const upload = useAction(async (file, amountFormat) => {
    setResult(null)
    const done = await recon.importBook(file, { currency, precision: 100, label: file.name, amountFormat })
    if (done.imported + done.skipped > 0) rememberImport()
    setResult(done)
    return done.imported + done.skipped > 0
  })

  return (
    <Section title="Livro" note="Os lançamentos que você registrou no seu sistema. Todas as fontes são comparadas com ele.">
      <BookWarning />
      {canWrite ? (
        <FileForm
          label="Arquivo do livro" submit="Importar livro" busyLabel="Importando…" kind="outline" busy={upload.busy} onSend={upload.run}
          hint="CSV, OFX, XLSX, XLS ou JSON, com colunas de data e valor. Saídas com sinal negativo."
        >
          <Field label="Moeda">
            <select value={currency} onChange={(e) => setCurrency(e.target.value)}>
              <option value="BRL">Real (BRL)</option>
              <option value="USD">Dólar (USD)</option>
              <option value="EUR">Euro (EUR)</option>
            </select>
          </Field>
        </FileForm>
      ) : <p className="note">Seu papel é só de leitura. Alguém do financeiro importa o livro.</p>}
      <Failure error={upload.error} />
      {result && <Imported result={result} />}
    </Section>
  )
}

function Imported({ result: { imported, skipped, rejected = [] } }) {
  const nothing = imported + skipped === 0
  return (
    <Notice tone={nothing ? 'error' : 'plain'} title={nothing ? 'Nada foi importado' : plural(imported, 'lançamento importado', 'lançamentos importados')}>
      {nothing && <p>Nenhuma linha do arquivo pôde ser lida. Confira se há colunas de data e de valor.</p>}
      {skipped > 0 && <p>{plural(skipped, 'já estava no livro e foi mantido', 'já estavam no livro e foram mantidos')}.</p>}
      {rejected.length > 0 && (
        <details>
          <summary>{plural(rejected.length, 'linha não pôde ser lida', 'linhas não puderam ser lidas')}</summary>
          <ul className="code" lang="en">{rejected.slice(0, 20).map((r, i) => <li key={i}>{r}</li>)}</ul>
        </details>
      )}
    </Notice>
  )
}
