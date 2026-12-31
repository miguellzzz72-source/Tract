// Comparing two files in one go: what the bank says and what the person sold. The API takes
// it in steps, and each one is safe to repeat: the same file twice adds nothing.

// The spreadsheet somebody without a system can fill in.
export const TEMPLATE = '\ufeffdata;valor;referencia;descricao\n14/01/2027;150,00;PED-1001;Venda no Pix\n14/01/2027;89,90;PED-1002;Venda no cartão\n15/01/2027;-12,50;TAR-01;Tarifa do banco\n'

// compareFiles runs the steps and says which one it is on. known is the account already
// created by a try that stopped halfway, so that trying again does not create another.
export async function compareFiles(api, { account, name, statement, sales, known, onStep, onAccount }) {
  onStep('Preparando a conta…')
  let source = account || known
  if (!source) {
    source = await api.createSource({ name: name.trim(), kind: 'file', currency: 'BRL', precision: 100 })
    onAccount(source)
  }
  if (statement.amountFormat && statement.amountFormat !== (source.config?.amount_format || '')) {
    // The format belongs to the account, so the next file starts from the right one.
    const { source_id: id, name: called, kind, config, currency, precision, active } = source
    source = await api.updateSource(id, { name: called, kind, currency, precision, active, config: { ...config, amount_format: statement.amountFormat } })
    onAccount(source)
  }

  onStep('Lendo o extrato…')
  const ingest = await api.upload(source.source_id, statement.file)

  onStep('Lendo as vendas…')
  const book = await api.importBook(sales.file, { currency: 'BRL', precision: 100, label: sales.file.name, amountFormat: sales.amountFormat })
  if (book.imported + book.skipped === 0) return { problem: 'sales', rejected: book.rejected || [] }

  onStep('Comparando linha por linha…')
  // A statement that was already here has no new lines, and then all of them are compared.
  const run = await api.match(source.source_id, ingest.record_count > 0 ? { ingest_id: ingest.ingest_id } : {})
  return { run }
}
