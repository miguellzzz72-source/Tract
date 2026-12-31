// Comparing two files in one go: what the bank says and what the person sold. The API takes
// it in steps, and each one is safe to repeat: the same file twice adds nothing.

// The spreadsheet somebody without a system can fill in.
export const TEMPLATE = '\ufeffdata;valor;referencia;descricao\n14/01/2027;150,00;PED-1001;Venda no Pix\n14/01/2027;89,90;PED-1002;Venda no cartão\n15/01/2027;-12,50;TAR-01;Tarifa do banco\n'

// settingsOf is what an update of a source has to send back, because it replaces them all.
export const settingsOf = ({ name, kind, currency, precision, active, config }) => ({ name, kind, currency, precision, active, config })

// compareFiles runs the steps and says which one it is on. known is the account already
// created by a try that stopped halfway, so that trying again does not create another. With balance, the sales are in the account's own
// ledger, and there is no second file.
export async function compareFiles(api, { account, name, statement, sales, balance = '', known, onStep, onAccount }) {
  onStep('Preparando a conta…')
  let source = account || known
  if (!source) {
    source = await api.createSource({ name: name.trim(), kind: 'file', currency: 'BRL', precision: 100 })
    onAccount(source)
  }
  // Both belong to the account, so the next file starts from the right ones.
  const config = { ...source.config, balance_id: balance, amount_format: statement.amountFormat || source.config?.amount_format || '' }
  if (config.balance_id !== (source.config?.balance_id || '') || config.amount_format !== (source.config?.amount_format || '')) {
    source = await api.updateSource(source.source_id, { ...settingsOf(source), config })
    onAccount(source)
  }

  onStep('Lendo o extrato…')
  const ingest = await api.upload(source.source_id, statement.file)

  onStep('Lendo as vendas…')
  if (!balance) {
    const book = await api.importBook(sales.file, { currency: 'BRL', precision: 100, label: sales.file.name, amountFormat: sales.amountFormat })
    if (book.imported + book.skipped === 0) return { problem: 'sales', rejected: book.rejected || [] }
  }

  onStep('Comparando linha por linha…')
  // A statement that was already here has no new lines, and then all of them are compared.
  const run = await api.match(source.source_id, ingest.record_count > 0 ? { ingest_id: ingest.ingest_id } : {})
  return { run }
}
