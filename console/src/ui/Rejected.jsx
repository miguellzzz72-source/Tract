import { number, plural } from '../format.js'
import { rejectedCount, rejectedLines } from '../rejected.js'

// Rejected lists the lines of a file that were left out. open is for right after the
// upload, when the person still has the file at hand.
export function Rejected({ ingest, open = false }) {
  if (!ingest) return null
  const count = rejectedCount(ingest)
  if (count === 0) {
    return ingest.error && !open ? (
      <details>
        <summary>O que aconteceu</summary>
        <p className="code" lang="en">{ingest.error}</p>
      </details>
    ) : null
  }
  const lines = rejectedLines(ingest)
  // A missing column is about the whole file, and is not a line to count.
  const whole = lines.length === 1 && !lines[0].where
  return (
    <details open={open}>
      <summary>{whole ? 'O arquivo não pôde ser lido' : plural(count, 'linha não pôde ser lida', 'linhas não puderam ser lidas')}</summary>
      <ul className="rejected" tabIndex={0} aria-label="Linhas que não puderam ser lidas">
        {lines.map(({ where, why }, i) => <li key={i}>{where && <strong>{where}: </strong>}{why}</li>)}
        {count > lines.length && <li>E mais {number(count - lines.length)}.</li>}
      </ul>
    </details>
  )
}
