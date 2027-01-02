// Client for the Tract API.
//
// The session is an HttpOnly cookie this code never sees. What it holds is the CSRF
// token, in memory only: a reload asks /console/auth/me for it again.

let csrfToken = ''
let onSessionEnd = () => {}

export function setCsrfToken(token) {
  csrfToken = token || ''
}

export function whenSessionEnds(callback) {
  onSessionEnd = callback
}

export class ApiError extends Error {
  constructor(status, code, detail, body) {
    super(detail || code)
    this.status = status
    this.code = code
    this.detail = detail
    this.body = body
  }
}

async function request(method, path, { json, form, headers = {}, signedIn = true, file = false } = {}) {
  const init = { method, headers: { ...headers }, credentials: 'same-origin' }
  if (json !== undefined) {
    init.headers['Content-Type'] = 'application/json'
    init.body = JSON.stringify(json)
  } else if (form) {
    init.body = form
  }
  if (method !== 'GET' && csrfToken) init.headers['X-Tract-CSRF'] = csrfToken

  let response
  try {
    response = await fetch(path, init)
  } catch {
    throw new ApiError(0, 'NETWORK', '')
  }
  if (file && response.ok) {
    try {
      return { blob: await response.blob(), name: /filename="([^"]+)"/.exec(response.headers.get('Content-Disposition') || '')?.[1] || 'tract-dados.zip' }
    } catch {
      throw new ApiError(0, 'NETWORK', '') // It stopped halfway.
    }
  }
  const text = await response.text()
  let body = null
  try {
    body = text ? JSON.parse(text) : null
  } catch {
    // A proxy in the middle can answer HTML. The status still says what happened.
  }
  if (response.ok) return body

  // A file or a provider that failed answers with the failed ingest and no code.
  const code = body?.error_detail?.code || (body?.ingest ? 'INGEST_FAILED' : `HTTP_${response.status}`)
  const detail = [body?.error_detail?.message, body?.error, body?.errors].find((v) => typeof v === 'string' && v) || ''
  if (response.status === 401 && signedIn) onSessionEnd()
  throw new ApiError(response.status, code, detail, body)
}

const get = (path) => request('GET', path)
const post = (path, json) => request('POST', path, { json: json ?? {} })
const put = (path, json) => request('PUT', path, { json })
const id = encodeURIComponent

function query(params) {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '' && value !== null) search.set(key, value)
  }
  const text = search.toString()
  return text ? `?${text}` : ''
}

export const auth = {
  status: () => request('GET', '/console/auth/status', { signedIn: false }),
  me: () => request('GET', '/console/auth/me', { signedIn: false }),
  login: (email, password, code) => request('POST', '/console/auth/login', { json: { email, password, code }, signedIn: false }),
  signup: (account) => request('POST', '/console/auth/signup', { json: account, signedIn: false }),
  forgot: (email) => request('POST', '/console/auth/forgot', { json: { email }, signedIn: false }),
  reset: (token, password) => request('POST', '/console/auth/reset', { json: { token, password }, signedIn: false }),
  verify: (token) => request('POST', '/console/auth/verify', { json: { token }, signedIn: false }),
  resendVerification: () => post('/console/auth/verify/resend'),
  // The master key goes in this one request and is kept nowhere.
  bootstrap: (masterKey, user) =>
    request('POST', '/console/auth/bootstrap', { json: user, headers: { 'X-Tract-Key': masterKey }, signedIn: false }),
  beginFactor: (password) => post('/console/auth/second-factor', { password }),
  enableFactor: (code) => post('/console/auth/second-factor/enable', { code }),
  disableFactor: (password, code) => post('/console/auth/second-factor/disable', { password, code }),
  // Where to go to sign in through the company's provider.
  sso: (email) => request('POST', '/console/auth/sso', { json: { email }, signedIn: false }),
  logout: () => post('/console/auth/logout'),
  changePassword: (current, next) => post('/console/auth/password', { current_password: current, new_password: next }),
}

export const users = {
  list: () => get('/console/users'),
  create: (user) => post('/console/users', user),
  update: (userId, change) => put(`/console/users/${id(userId)}`, change),
}

export const account = {
  // Everything the account has, in one ZIP.
  takeout: () => request('GET', '/console/export', { file: true }),
}

export const activity = {
  list: (params = {}) => get(`/console/activity${query(params)}`),
  // A plain link: the browser saves the file, and the session goes with it.
  csv: (params = {}) => `/console/activity.csv${query(params)}`,
}

export const sso = {
  get: () => get('/console/sso'),
  save: ({ issuer, client_id, client_secret, domain, default_role, required }) =>
    put('/console/sso', { issuer, client_id, client_secret, domain, default_role, required }),
  verify: () => post('/console/sso/verify'),
  remove: () => request('DELETE', '/console/sso'),
}

export const assistants = {
  list: () => get('/console/assistants'),
  // What the assistant put in its address goes back as it came; the server checks it.
  request: (asked) => get(`/console/assistants/request${query(asked)}`),
  answer: (answer) => post('/console/assistants', answer),
  disconnect: (assistantId) => request('DELETE', `/console/assistants/${id(assistantId)}`),
}

export const recon = {
  sources: () => get('/reconciliation/sources?limit=200'),
  source: (sourceId) => get(`/reconciliation/sources/${id(sourceId)}`),
  preview: (body) => post('/reconciliation/sources/preview', body),
  createSource: (source) => post('/reconciliation/sources', source),
  updateSource: (sourceId, source) => put(`/reconciliation/sources/${id(sourceId)}`, source),
  connect: (provider, body) => post(`/reconciliation/connect/${id(provider)}`, body),
  setFees: (sourceId, contract) => put(`/reconciliation/sources/${id(sourceId)}/fees`, contract),
  runFees: (runId) => get(`/reconciliation/runs/${id(runId)}/fees`),
  pull: (sourceId) => post(`/reconciliation/sources/${id(sourceId)}/pull`),
  upload(sourceId, file) {
    const form = new FormData()
    form.append('file', file)
    return request('POST', `/reconciliation/sources/${id(sourceId)}/upload`, { form })
  },
  setOpenPayments: (sourceId, open) => put(`/reconciliation/sources/${id(sourceId)}/open-payments`, open),
  pushRecords: (sourceId, records) => post(`/reconciliation/sources/${id(sourceId)}/records`, records),
  ingests: (params = {}) => get(`/reconciliation/ingests${query({ limit: 100, ...params })}`),
  records: (ingestId, offset = 0) => get(`/reconciliation/ingests/${id(ingestId)}/records${query({ limit: 500, offset })}`),

  importBook(file, { currency, precision, label, amountFormat }) {
    const form = new FormData()
    form.append('currency', currency)
    form.append('precision', String(precision))
    if (label) form.append('label', label)
    if (amountFormat) form.append('amount_format', amountFormat)
    form.append('file', file)
    return request('POST', '/reconciliation/ledger/import', { form })
  },
  pushEntries: (body) => post('/reconciliation/ledger/entries', body),

  match: (sourceId, body) => post(`/reconciliation/sources/${id(sourceId)}/match`, body),
  runs: (params = {}) => get(`/reconciliation/runs${query({ limit: 50, ...params })}`),
  run: (runId) => get(`/reconciliation/runs/${id(runId)}`),
  pairs: (runId, params = {}) => get(`/reconciliation/runs/${id(runId)}/pairs${query({ limit: 100, ...params })}`),
  reviewPair: (pairId, decision) => post(`/reconciliation/pairs/${id(pairId)}/review`, { decision }),

  payments: (params = {}) => get(`/reconciliation/payments${query(params)}`),
  paymentSummary: (params = {}) => get(`/reconciliation/payments/summary${query(params)}`),

  cases: (runId, params = {}) => get(`/reconciliation/runs/${id(runId)}/cases${query({ limit: 50, ...params })}`),
  caseSummary: (runId) => get(`/reconciliation/runs/${id(runId)}/cases/summary`),
  findings: (runId, params = {}) => get(`/reconciliation/runs/${id(runId)}/exceptions${query({ limit: 100, ...params })}`),
  findingSummary: (runId) => get(`/reconciliation/runs/${id(runId)}/exceptions/summary`),
  resolve: (findingId, status, resolution) =>
    post(`/reconciliation/exceptions/${id(findingId)}/resolve`, { status, resolution }),
  resolveMany: (runId, findingIds, status, resolution) =>
    post(`/reconciliation/runs/${id(runId)}/exceptions/resolve`, { status, resolution, exception_ids: findingIds }),

  close: (runId, note) => post(`/reconciliation/runs/${id(runId)}/close`, { note }),
  closes: (params = {}) => get(`/reconciliation/closes${query({ limit: 50, ...params })}`),
}

export const keys = {
  list: () => get('/api-keys'),
  create: (key) => post('/api-keys', key),
  revoke: (keyId) => request('DELETE', `/api-keys/${id(keyId)}`),
}

// The notice of the day, on the phones of the person who is signed in.
export const notices = {
  today: () => get('/console/today'),
  devices: () => get('/console/devices'),
  add: (device) => post('/console/devices', device),
  change: (deviceId, change) => put(`/console/devices/${id(deviceId)}`, change),
  remove: (deviceId) => request('DELETE', `/console/devices/${id(deviceId)}`),
  test: (deviceId) => post(`/console/devices/${id(deviceId)}/test`),
}

export const webhooks = {
  list: () => get('/webhooks'),
  get: (webhookId) => get(`/webhooks/${id(webhookId)}`),
  create: (webhook) => post('/webhooks', webhook),
  update: (webhookId, change) => put(`/webhooks/${id(webhookId)}`, change),
  remove: (webhookId) => request('DELETE', `/webhooks/${id(webhookId)}`),
  renew: (webhookId) => post(`/webhooks/${id(webhookId)}/secret`),
  test: (webhookId) => post(`/webhooks/${id(webhookId)}/test`),
  deliveries: (webhookId, params = {}) => get(`/webhooks/${id(webhookId)}/deliveries${query({ limit: 25, ...params })}`),
  delivery: (webhookId, deliveryId) => get(`/webhooks/${id(webhookId)}/deliveries/${id(deliveryId)}`),
  resend: (webhookId, deliveryId) => post(`/webhooks/${id(webhookId)}/deliveries/${id(deliveryId)}/resend`),
}

export const ledger = {
  balances: () => get('/balances?limit=100'),
  // Queued ones are left out unless asked for: each has another row once it is done.
  transactions({ status, place, limit, offset }) {
    const where = (field, value) => ({ field, operator: 'eq', value })
    // A list matches all of its filters or any of them, so by place the status is left alone.
    return post('/transactions/filter', place
      ? { filters: [where('source', place), where('destination', place)], logical_operator: 'or', limit, offset }
      : { filters: [status ? where('status', status) : { field: 'status', operator: 'ne', value: 'QUEUED' }], limit, offset })
  },
  record: (transaction) => post('/transactions', transaction),
  refund: (transactionId) => post(`/refund-transaction/${id(transactionId)}`, { skip_queue: true }),
  settle: (transactionId, status) => put(`/transactions/inflight/${id(transactionId)}`, { status, skip_queue: true }),
}

export const billing = {
  subscription: () => get('/billing/subscription'),
  trial: () => post('/billing/trial'),
  checkout: (planId, interval, extras, payer) => post('/billing/checkout', { plan_id: planId, interval, extras, payer }),
  profile: () => get('/billing/profile'),
  saveProfile: ({ company, country, tax_id, phone, segment, customers }) =>
    put('/billing/profile', { company, country, tax_id, phone, segment, customers }),
  invoices: () => get('/billing/invoices'),
  claim: (chargeId) => post(`/billing/invoices/${id(chargeId)}/claim`),
  cancel: () => post('/billing/cancel'),
  receipts: () => get('/billing/receipts'),
  readStatement(file) {
    const form = new FormData()
    form.append('file', file)
    return request('POST', '/billing/receipts/statement', { form })
  },
  confirmPayments: (payments) => post('/billing/receipts/confirm', { payments }),
  settle: (chargeId, status) => put(`/billing/receipts/${id(chargeId)}`, { status }),
  license: () => post('/billing/license'),
}
