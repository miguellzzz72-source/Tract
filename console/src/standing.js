// standing are the reconciliations that say how things are now, the newest first: the last one
// of each statement. A line comes in one statement only, so what was left open in January is
// still there after February's is sent. One of the whole source covers the ones before it.
// The server has the same rule for assistants, in internal/assistant.
export function standing(runs) {
  const seen = new Set()
  const whole = new Set()
  return runs.filter((run) => {
    const key = `${run.source_id} ${run.ingest_id || ''}`
    if (run.status !== 'completed' || whole.has(run.source_id) || seen.has(key)) return false
    seen.add(key)
    if (!run.ingest_id) whole.add(run.source_id)
    return true
  })
}
