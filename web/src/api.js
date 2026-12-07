// Thin client for the Tract workflow API.
//
// Every call goes through request(), which keeps one place for the auth header,
// the error shape and the base URL. The API answers errors with a dual payload
// (legacy `error` string plus structured `error_detail`); this client prefers
// the structured one and falls back so an older server still works.

const KEY_STORAGE = 'tract.apiKey'

export function getApiKey() {
  return localStorage.getItem(KEY_STORAGE) || ''
}

export function setApiKey(key) {
  if (key) localStorage.setItem(KEY_STORAGE, key)
  else localStorage.removeItem(KEY_STORAGE)
}

export class ApiError extends Error {
  constructor(message, status, detail) {
    super(message)
    this.status = status
    this.detail = detail
  }
}

async function request(path, { method = 'GET', body } = {}) {
  const headers = { 'Content-Type': 'application/json' }
  const key = getApiKey()
  if (key) headers['X-Tract-Key'] = key

  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  })

  const text = await res.text()
  let data = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = null
    }
  }

  if (!res.ok) {
    const detail = data?.error_detail || null
    const message =
      detail?.message ||
      (typeof data?.error === 'string' ? data.error : '') ||
      (typeof data?.errors === 'string' ? data.errors : '') ||
      `${res.status} ${res.statusText}`
    throw new ApiError(message, res.status, detail)
  }
  return data
}

export const api = {
  listWorkflows: (status) =>
    request(`/workflows${status ? `?status=${encodeURIComponent(status)}` : ''}`),

  getWorkflow: (id, version) =>
    request(`/workflows/${id}${version ? `?version=${version}` : ''}`),

  versions: (id) => request(`/workflows/${id}/versions`),

  createWorkflow: (graph) => request('/workflows', { method: 'POST', body: graph }),

  updateWorkflow: (id, graph) =>
    request(`/workflows/${id}`, { method: 'PUT', body: graph }),

  createVersion: (id, graph) =>
    request(`/workflows/${id}/versions`, { method: 'POST', body: graph }),

  publish: (id) => request(`/workflows/${id}/publish`, { method: 'POST' }),

  archive: (id) => request(`/workflows/${id}/archive`, { method: 'POST' }),

  validate: (graph) => request('/workflows/validate', { method: 'POST', body: graph }),

  activities: () => request('/workflow-activities'),

  startRun: (id, { input, execute }) =>
    request(`/workflows/${id}/runs`, {
      method: 'POST',
      body: { input: input || {}, execute: execute || 'async' },
    }),

  listRuns: (workflowId) =>
    request(`/workflow-runs${workflowId ? `?workflow_id=${encodeURIComponent(workflowId)}` : ''}`),

  getRun: (runId) => request(`/workflow-runs/${runId}`),

  steps: (runId) => request(`/workflow-runs/${runId}/steps`),

  cancelRun: (runId) => request(`/workflow-runs/${runId}/cancel`, { method: 'POST' }),

  resumeRun: (runId) => request(`/workflow-runs/${runId}/resume`, { method: 'POST' }),
}
