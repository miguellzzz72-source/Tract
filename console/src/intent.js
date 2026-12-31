// The plan somebody picked on the site before they had an account. It waits in this tab while
// they sign up or go to their company's sign-in and back.

const KEY = 'tract-plano'
const LASTS = 60 * 60 * 1000

// The screen's address, so that the site can link to it.
export const BUY = 'assinar'

export const plansSold = ['starter', 'pro']

// fromParams reads the address: #/assinar?plano=pro&ciclo=anual
export function fromParams(params) {
  const plan = params.get('plano')
  return { plan: plansSold.includes(plan) ? plan : 'starter', interval: params.get('ciclo') === 'anual' ? 'yearly' : 'monthly' }
}

export const toParams = ({ plan, interval }) => ({ plano: plan, ...(interval === 'yearly' && { ciclo: 'anual' }) })

export function remember(choice, storage = sessionStorage, now = Date.now()) {
  try {
    storage.setItem(KEY, JSON.stringify({ ...choice, until: now + LASTS }))
  } catch { /* A browser that keeps nothing asks again. */ }
}

export function remembered(storage = sessionStorage, now = Date.now()) {
  try {
    const { plan, interval, until } = JSON.parse(storage.getItem(KEY))
    return until > now && plansSold.includes(plan) ? { plan, interval } : null
  } catch {
    return null
  }
}

export function forget(storage = sessionStorage) {
  try {
    storage.removeItem(KEY)
  } catch { /* There was nothing. */ }
}
