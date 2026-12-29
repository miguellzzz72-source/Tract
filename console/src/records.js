import { recon } from './api.js'

const RECORD_PAGE = 500
const MAX_RECORD_PAGES = 4

// The pairs carry identifiers. What the statement line says comes from the ingest.
export async function loadRecords(run) {
  const ingests = run.ingest_id
    ? [{ ingest_id: run.ingest_id }]
    : (await recon.ingests({ source_id: run.source_id })).filter((i) => i.record_count > 0).slice(0, MAX_RECORD_PAGES)
  const records = new Map()
  for (const { ingest_id: ingest } of ingests) {
    for (let page = 0; page < MAX_RECORD_PAGES; page++) {
      const batch = await recon.records(ingest, page * RECORD_PAGE)
      batch.forEach((r) => records.set(r.record_id, r))
      if (batch.length < RECORD_PAGE) break
    }
  }
  return records
}

// A file without identifiers gets derived ones, which say nothing to a person.
export const isDerived = (id) => /^[0-9a-f]{32}$/.test(id || '')
