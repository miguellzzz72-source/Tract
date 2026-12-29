// Deciding many findings at once.

import { number, plural } from './format.js'

// What the server takes in one request, MaxBulkFindings in reconciliation/exceptions_bulk.go.
export const MAX_SELECTED = 1000

const PAGE = 500

export function toggle(selected, id) {
  const next = new Set(selected)
  if (!next.delete(id)) next.add(id)
  return next
}

// collectOpen reads the identifiers of a whole filter, page by page. The person confirms
// exactly these, and more says there were others beyond the limit.
export async function collectOpen(fetchPage) {
  const ids = new Set()
  for (let offset = 0; offset < MAX_SELECTED; offset += PAGE) {
    const batch = await fetchPage(offset, PAGE)
    batch.forEach((finding) => ids.add(finding.exception_id))
    if (batch.length < PAGE) return { ids, more: false }
  }
  return { ids, more: (await fetchPage(MAX_SELECTED, 1)).length > 0 }
}

export function question(status, count) {
  const found = plural(count, 'achado', 'achados')
  const act = status === 'ignored' ? `Dispensar ${found}` : `Marcar ${found} como ${count === 1 ? 'resolvido' : 'resolvidos'}`
  return `${act}? Não dá para desfazer.`
}

// outcome reads the server's answer. What was left out is said, never left to be noticed.
export function outcome({ status, changed, skipped }) {
  const [one, many] = status === 'ignored' ? ['achado dispensado', 'achados dispensados'] : ['achado resolvido', 'achados resolvidos']
  return {
    title: changed === 0 ? 'Nenhum achado mudou' : plural(changed, one, many),
    left: skipped === 0 ? ''
      : skipped === 1 ? '1 ficou como estava, porque já tinha sido decidido.'
        : `${number(skipped)} ficaram como estavam, porque já tinham sido decididos.`,
  }
}
