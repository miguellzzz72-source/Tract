// What the browser can do about the notice of the day, and what to call it.

// support says whether this browser can take notices, or what is missing. On an iPhone only an
// app on the home screen can.
export function support({ agent, standalone, serviceWorker, pushManager, notification }) {
  const apple = /iPhone|iPad|iPod/.test(agent)
  if (serviceWorker && pushManager && notification) return notification === 'denied' ? 'denied' : 'yes'
  return apple && !standalone ? 'install' : 'no'
}

export const here = () => support({
  agent: navigator.userAgent,
  standalone: window.matchMedia('(display-mode: standalone)').matches || navigator.standalone === true,
  serviceWorker: 'serviceWorker' in navigator,
  pushManager: 'PushManager' in window,
  notification: 'Notification' in window && Notification.permission,
})

// nameOf calls a browser by what the person knows it as.
export function nameOf(agent) {
  const browser = [[/Edg\//, 'Edge'], [/OPR\//, 'Opera'], [/SamsungBrowser/, 'Internet da Samsung'], [/Firefox|FxiOS/, 'Firefox'], [/Chrome|CriOS/, 'Chrome'], [/Safari/, 'Safari']]
    .find(([mark]) => mark.test(agent))?.[1]
  const device = [[/iPhone/, 'iPhone'], [/iPad/, 'iPad'], [/Android/, 'Android'], [/Windows/, 'Windows'], [/Macintosh/, 'Mac'], [/Linux/, 'Linux']]
    .find(([mark]) => mark.test(agent))?.[1]
  return [browser, device].filter(Boolean).join(' no ') || 'Navegador'
}

// bytesOf reads the key of the server, which the browser wants as bytes.
export function bytesOf(key) {
  const text = atob(key.replace(/-/g, '+').replace(/_/g, '/'))
  return Uint8Array.from(text, (c) => c.charCodeAt(0))
}

// The server does not say which of the devices is this one, and the browser remembers.
const KEPT = 'tract:aparelho'
export const remembered = () => { try { return localStorage.getItem(KEPT) || '' } catch { return '' } }
export const remember = (id) => { try { if (id) localStorage.setItem(KEPT, id); else localStorage.removeItem(KEPT) } catch { /* It asks again next time. */ } }

// subscribe asks the person and then the browser. It answers null when the person says no.
export async function subscribe(publicKey) {
  if (await Notification.requestPermission() !== 'granted') return null
  await navigator.serviceWorker.register(`${import.meta.env.BASE_URL}sw.js`)
  const { pushManager } = await navigator.serviceWorker.ready
  const options = { userVisibleOnly: true, applicationServerKey: bytesOf(publicKey) }
  try {
    return (await pushManager.subscribe(options)).toJSON()
  } catch (error) {
    // One made for another server, as after moving Tract, has to go before.
    const old = await pushManager.getSubscription()
    if (!old) throw error
    await old.unsubscribe()
    return (await pushManager.subscribe(options)).toJSON()
  }
}

export async function unsubscribe() {
  const worker = await navigator.serviceWorker?.getRegistration(import.meta.env.BASE_URL)
  const subscription = await worker?.pushManager.getSubscription()
  await subscription?.unsubscribe()
}

// found says the money out of place in the first line and how it is going in the second.
export function found({ found: all, settled, since }, { money, date }) {
  if (all.cases === 0) return null
  const sum = (list) => list.map((m) => money(m.amount, m.currency)).join(' e ')
  const cases = all.cases === 1 ? '1 caso' : `${all.cases} casos`
  const done = settled.cases === 0 ? 'nenhum resolvido ainda' : settled.cases === all.cases ? 'todos resolvidos' : `${settled.cases} ${settled.cases === 1 ? 'resolvido' : 'resolvidos'}`
  return { amount: sum(all.money) || cases, text: `em ${cases}, ${done}`, since: since ? date(since) : '' }
}
