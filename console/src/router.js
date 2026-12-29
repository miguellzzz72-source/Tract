// Routes live in the hash, so the server only has to serve one file and a reload or a
// shared link lands on the same screen.

import { useSyncExternalStore } from 'react'

function subscribe(callback) {
  window.addEventListener('hashchange', callback)
  return () => window.removeEventListener('hashchange', callback)
}

const read = () => window.location.hash

export function parse(hash) {
  const [path, search = ''] = hash.replace(/^#\/?/, '').split('?')
  const parts = path.split('/').filter(Boolean).map((part) => {
    try {
      return decodeURIComponent(part)
    } catch {
      return part
    }
  })
  return { screen: parts[0] || 'inicio', id: parts[1], params: new URLSearchParams(search) }
}

export const useRoute = () => parse(useSyncExternalStore(subscribe, read))

export function href(screen, id, params) {
  const search = params ? new URLSearchParams(params).toString() : ''
  return `#/${screen}${id ? `/${encodeURIComponent(id)}` : ''}${search ? `?${search}` : ''}`
}

export function go(...args) {
  window.location.hash = href(...args)
}
