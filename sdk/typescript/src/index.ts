import { Caller, type Config, type Options, TractError, type Upload } from './core.js'
import * as groups from './generated.js'

export { HOSTED, TractError, type Config, type Options, type Upload } from './core.js'
export * from './generated.js'
export { money, plain } from './money.js'
export { verifyEvent, verifyWebhook, type EventCheck, type WebhookCheck } from './webhooks.js'

/** Transactions that can be sent again without moving the money twice. */
export class SafeTransactions extends groups.Transactions {
  /**
   * Records a transaction. The reference is yours and is taken once, so when the network
   * fails on the way this sends it again, and answers with the first one if that had arrived.
   */
  override async create(body: groups.RecordTransaction, options: Options = {}): Promise<groups.Transaction> {
    const { maxRetries, ...rest } = options
    let unsure = false
    const once = async (): Promise<groups.Transaction> => {
      try {
        return await this.api.call('POST', '/transactions', { body }, { ...rest, maxRetries: 0 })
      } catch (error) {
        if (!(error instanceof TractError)) throw error
        if (unsure && error.code === 'TXN_DUPLICATE_REFERENCE' && !body.dry_run) return this.byReference(body.reference, rest)
        if ([0, 500, 502, 504].includes(error.status)) unsure = true
        throw error
      }
    }
    return this.api.repeat(once, true, { ...rest, maxRetries })
  }
}

export interface Check {
  /** What the bank says. */
  statement: Upload
  /** What you sold. */
  sales: Upload
  /** The account the statement is from. It is created when there is none with this name. */
  account: string
  currency?: string
  /** 100 for cents. */
  precision?: number
  /** How amounts are written: 1234.56 is plain, 1.234,56 is br and 1,234.56 is us. */
  amountFormat?: 'plain' | 'br' | 'us'
}

export interface Checked {
  run: groups.Run
  /** What does not match, the worst first. */
  findings: groups.Finding[]
  balanced: boolean
}

/**
 * Tract is the client.
 *
 *     const tract = new Tract({ apiKey: process.env.TRACT_API_KEY })
 *     await tract.transactions.create({ ...money('150.00', 'BRL'), source: '@clientes', destination: '@caixa', reference: 'pedido-1', description: 'Venda' })
 */
export class Tract extends groups.Groups {
  override readonly transactions: SafeTransactions

  constructor(config: Config = {}) {
    const api = new Caller(config)
    super(api)
    this.transactions = new SafeTransactions(api)
  }

  /** Compares a bank statement with your sales, and says what does not match. The same files twice change nothing. */
  async check({ statement, sales, account, currency = 'BRL', precision = 100, amountFormat }: Check, options?: Options): Promise<Checked> {
    let source: groups.Source | undefined
    for await (const s of this.sources.listAll({ active: 'true' }, options)) if (s.name === account && s.kind === 'file') source ??= s
    source ??= await this.sources.create({ name: account, kind: 'file', currency, precision, active: true, config: { amount_format: amountFormat } } as groups.SourceRequest, options)
    const id = source.source_id!
    const ingest = await this.sources.upload(id, statement, options)
    await this.book.upload(sales, { currency, precision, label: sales.name, amount_format: amountFormat }, options)
    const run = await this.sources.match(id, (ingest.record_count ?? 0) > 0 ? { ingest_id: ingest.ingest_id } : {}, options)
    const findings: groups.Finding[] = []
    for await (const finding of this.runs.findingsAll(run.run_id!, { status: 'open' }, options)) findings.push(finding)
    const weight = { high: 0, medium: 1, low: 2 }
    findings.sort((a, b) => weight[a.severity ?? 'low'] - weight[b.severity ?? 'low'])
    return { run, findings, balanced: findings.length === 0 }
  }
}

export default Tract
