// How a request is made: with a key, a time limit, and more than one try when that is safe.

export interface Config {
  /** Created at "Chaves de API" in the app. Read from TRACT_API_KEY when left out. */
  apiKey?: string
  /** Where Tract is. Read from TRACT_URL when left out. The hosted app is the default. */
  baseUrl?: string
  /** How many times a request is made again when the server could not take it. 2 by default. */
  maxRetries?: number
  /** How long one try may take, in milliseconds. 60 seconds by default. */
  timeoutMs?: number
  /** Lets the key travel without HTTPS to a server that is not this computer. */
  allowInsecure?: boolean
  /** Your own fetch, for tests or a proxy. */
  fetch?: typeof fetch
}

export interface Options {
  signal?: AbortSignal
  timeoutMs?: number
  maxRetries?: number
}

/** A file to send. In Node, `{ name: 'extrato.ofx', data: await readFile('extrato.ofx') }`. */
export type Upload = { name: string; data: string | Uint8Array | Blob } | File

interface Request {
  query?: object
  body?: unknown
  file?: Upload
  form?: object
  /** Doing it twice is the same as doing it once. */
  repeatable?: boolean
}

export const HOSTED = 'https://tractledger.onrender.com'

/** What the server answered when it did not do what was asked. `code` does not change between versions. */
export class TractError extends Error {
  override readonly name = 'TractError'

  constructor(
    /** 0 when no answer came. */
    readonly status: number,
    /** As in TXN_INSUFFICIENT_FUNDS. NETWORK and TIMEOUT are this library's. */
    readonly code: string,
    message: string,
    readonly details?: unknown,
    options?: ErrorOptions,
  ) {
    super(message, options)
  }
}

const environment = (name: string): string | undefined =>
  (globalThis as { process?: { env?: Record<string, string | undefined> } }).process?.env?.[name]

/** seg makes one piece of a path out of an id, whatever is in it. */
export function seg(id: string): string {
  if (typeof id !== 'string' || id === '' || id === '.' || id === '..') throw new TypeError(`"${id}" is not an id`)
  return encodeURIComponent(id)
}

// A whole number above 2^53 would lose its last digits, and an amount cannot.
function parse(text: string): unknown {
  return JSON.parse(text, function (this: unknown, _key: string, value: unknown, context?: { source?: string }) {
    return typeof value === 'number' && !Number.isSafeInteger(value) && /^-?\d+$/.test(context?.source ?? '') ? BigInt(context!.source!) : value
  } as (key: string, value: unknown) => unknown)
}

// JSON.stringify refuses a bigint. It goes in as a text with a mark, and then the quotes and
// the mark come off.
const mark = `\u0000${Math.random()}:`
const marked = new RegExp(`"${mark.replace('\u0000', '\\\\u0000')}(-?\\d+)"`, 'g')

export const write = (body: unknown): string =>
  JSON.stringify(body, (_key, value: unknown) => (typeof value === 'bigint' ? `${mark}${value}` : value)).replace(marked, '$1')

function search(query: object = {}): string {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null) continue
    for (const one of Array.isArray(value) ? value : [value]) params.append(key, one instanceof Date ? one.toISOString() : String(one))
  }
  const text = params.toString()
  return text && `?${text}`
}

const sleep = (ms: number, signal?: AbortSignal) =>
  new Promise<void>((done, fail) => {
    if (signal?.aborted) return fail(signal.reason)
    const stop = () => { clearTimeout(timer); fail(signal!.reason) }
    const timer = setTimeout(() => { signal?.removeEventListener('abort', stop); done() }, ms)
    signal?.addEventListener('abort', stop, { once: true })
  })

/** Caller makes the requests of one key. */
export class Caller {
  readonly baseUrl: string
  readonly #key: string
  readonly #config: Config

  constructor(config: Config = {}) {
    const key = config.apiKey ?? environment('TRACT_API_KEY')
    if (!key) throw new TypeError('Tract needs an API key: new Tract({ apiKey }) or TRACT_API_KEY')
    const url = new URL(config.baseUrl ?? environment('TRACT_URL') ?? HOSTED)
    const local = /^(localhost|127\.0\.0\.1|\[::1\]|.*\.localhost)$/.test(url.hostname)
    if (url.protocol !== 'https:' && !local && !config.allowInsecure) {
      throw new TypeError(`${url.origin} is not HTTPS, and the key would be readable on the way. Set allowInsecure if that is meant`)
    }
    this.baseUrl = url.href.replace(/\/+$/, '')
    this.#key = key
    this.#config = config
  }

  async call<T>(method: string, path: string, request: Request = {}, options: Options = {}): Promise<T> {
    return this.repeat(() => this.#once<T>(method, path, request, options), request.repeatable ?? method !== 'POST', options)
  }

  /** repeat tries again what failed, when that is safe. */
  async repeat<T>(once: () => Promise<T>, repeatable: boolean, options: Options = {}): Promise<T> {
    const retries = options.maxRetries ?? this.#config.maxRetries ?? 2
    for (let attempt = 0; ; attempt++) {
      try {
        return await once()
      } catch (error) {
        if (!(error instanceof TractError) || attempt >= retries || !worthRepeating(error, repeatable)) throw error
        const asked = (error as { retryAfter?: number }).retryAfter
        await sleep(asked ?? 500 * 2 ** attempt * (0.5 + Math.random() / 2), options.signal)
      }
    }
  }

  async #once<T>(method: string, path: string, request: Request, options: Options): Promise<T> {
    const limit = AbortSignal.timeout(options.timeoutMs ?? this.#config.timeoutMs ?? 60_000)
    const headers: Record<string, string> = { 'X-Tract-Key': this.#key, Accept: 'application/json' }
    let body: string | FormData | undefined
    if (request.file) {
      body = form(request.file, request.form)
    } else if (request.body !== undefined) {
      headers['Content-Type'] = 'application/json'
      body = write(request.body)
    }
    let response: Response, text: string
    try {
      response = await (this.#config.fetch ?? fetch)(this.baseUrl + path + search(request.query), {
        method, headers, body, redirect: 'error', signal: options.signal ? AbortSignal.any([limit, options.signal]) : limit,
      })
      text = await response.text()
    } catch (cause) {
      if (options.signal?.aborted) throw cause
      throw limit.aborted
        ? new TractError(0, 'TIMEOUT', 'Tract took too long to answer', undefined, { cause })
        : new TractError(0, 'NETWORK', 'Tract could not be reached', undefined, { cause })
    }
    let answer: unknown
    try {
      answer = text ? parse(text) : undefined
    } catch {
      // Something in the middle answered. Its status still says what happened.
      if (response.ok) throw new TractError(response.status, 'NETWORK', 'the answer is not from Tract')
    }
    if (response.ok) return answer as T
    throw failure(response, answer)
  }
}

function form(file: Upload, fields: object = {}): FormData {
  const data = new FormData()
  for (const [key, value] of Object.entries(fields)) if (value !== undefined && value !== null) data.append(key, String(value))
  if ('data' in file) data.append('file', file.data instanceof Blob ? file.data : new Blob([file.data as BlobPart]), file.name)
  else data.append('file', file, file.name)
  return data
}

function failure(response: Response, answer: unknown): TractError {
  const body = (answer ?? {}) as { error?: unknown; error_detail?: { code?: string; message?: string; details?: unknown } }
  const message = body.error_detail?.message ?? (typeof body.error === 'string' ? body.error : `HTTP ${response.status}`)
  const error = new TractError(response.status, body.error_detail?.code ?? `HTTP_${response.status}`, message, body.error_detail?.details ?? answer)
  const after = Number(response.headers.get('Retry-After'))
  if (after > 0) Object.assign(error, { retryAfter: Math.min(after, 30) * 1000 })
  return error
}

// 429 and 503 say that nothing was done. After any other failure nobody knows, so only what
// can be done twice is done again.
function worthRepeating({ status }: TractError, repeatable: boolean): boolean {
  return status === 429 || status === 503 || (repeatable && [0, 500, 502, 504].includes(status))
}

/** pages asks for one page after the other until one comes short. */
export async function* pages<T, Q extends { limit?: number; offset?: number }>(ask: (query: Q) => Promise<T[]>, query: Q): AsyncGenerator<T> {
  const limit = query.limit ?? 100
  for (let offset = query.offset ?? 0; ; offset += limit) {
    const page = (await ask({ ...query, limit, offset })) ?? []
    yield* page
    if (page.length < limit) return
  }
}
