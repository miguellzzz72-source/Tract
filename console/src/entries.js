// How a statement line and an entry of the book are called on screen: by what a person
// wrote on them, and never by an identifier the server made up.

// A file without identifiers gets derived ones, which say nothing to a person.
export const isDerived = (id) => /^(derived_)?[0-9a-f]{32}$/.test(id || '')

const given = (id) => (isDerived(id) ? '' : id)

export const entryName = (entry) => entry.reference || entry.description || given(entry.external_id) || ''

export function entryTitle(entry) {
  if (!entry) return 'Lançamento'
  return entryName(entry) || 'Lançamento sem identificação'
}

export function entryLabel(entry) {
  const title = entryTitle(entry)
  return entry?.description && entry.description !== title ? `${title}, ${entry.description}` : title
}

// groupNames is a group in one line. Its entries often share the reference.
export function groupNames(entries) {
  const names = [...new Set(entries.map(entryTitle))]
  return names.slice(0, 3).join(', ') + (names.length > 3 ? ` e mais ${names.length - 3}` : '')
}

// The record may still be loading, or be gone. externalId is what the pair says.
export const lineTitle = (record, externalId) =>
  record?.reference || given(record?.external_id || externalId) || record?.description || 'Linha sem identificação'

// withoutIds names the entries in a sentence that carries their identifiers. The longest
// goes first, so one that starts like another is not cut in half.
export function withoutIds(text, { internal_ids: ids = [], ledger_entries: entries = [] }) {
  return [...ids].sort((a, b) => b.length - a.length).reduce(
    (out, id) => out.replaceAll(id, () => entryTitle(entries.find((e) => e.internal_id === id))), text)
}
