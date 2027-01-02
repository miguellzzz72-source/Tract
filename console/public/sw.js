// Shows the notice of the day when it arrives, and opens its screen when it is touched. It keeps
// no page and no data: the app always comes from the server.

self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()))

self.addEventListener('push', (event) => {
  let notice = {}
  try { notice = event.data.json() } catch { /* The browser asks for something to be shown. */ }
  event.waitUntil(self.registration.showNotification(notice.title || 'Tract', {
    body: notice.body || 'Abra para ver como está o dia.',
    icon: 'icone-192.png',
    badge: 'sinal-96.png',
    lang: 'pt-BR',
    // One at a time: today's takes the place of yesterday's.
    tag: 'resumo',
    renotify: true,
    data: { url: notice.url || '#/' },
  }))
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const scope = self.registration.scope
  const to = new URL(event.notification.data?.url || '#/', scope)
  if (!to.href.startsWith(scope)) return
  event.waitUntil((async () => {
    const open = (await self.clients.matchAll({ type: 'window', includeUncontrolled: true })).find((c) => c.url.startsWith(scope))
    if (!open) return self.clients.openWindow(to.href)
    await open.focus()
    // The app reads the address after the #, and hears this.
    return open.postMessage({ go: to.hash })
  })())
})
