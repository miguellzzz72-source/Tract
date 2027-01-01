export interface WebhookCheck {
  /** The body exactly as it came, before anything reads it as JSON. */
  payload: string
  /** The X-Tract-Signature header. */
  signature: string | null | undefined
  /** The X-Tract-Timestamp header. */
  timestamp: string | null | undefined
  secret: string
  /** How old a notice may be, in seconds. Five minutes by default. */
  toleranceSeconds?: number
}

/** verifyWebhook says whether a notice of a server you run is from it and is recent. Do not act on one that is not. */
export async function verifyWebhook({ payload, signature, timestamp, secret, toleranceSeconds = 300 }: WebhookCheck): Promise<boolean> {
  if (!secret) throw new TypeError('verifyWebhook needs the secret, or anybody could sign')
  if (!signature || !/^[0-9a-f]{64}$/.test(signature) || !timestamp || !/^\d+$/.test(timestamp)) return false
  if (Math.abs(Date.now() / 1000 - Number(timestamp)) > toleranceSeconds) return false
  const bytes = new TextEncoder()
  const key = await crypto.subtle.importKey('raw', bytes.encode(secret), { name: 'HMAC', hash: 'SHA-256' }, false, ['verify'])
  // verify compares in constant time.
  return crypto.subtle.verify('HMAC', key, Uint8Array.from(signature.match(/../g)!, (h) => parseInt(h, 16)), bytes.encode(`${timestamp}.${payload}`))
}

export interface EventCheck {
  /** The body exactly as it came, before anything reads it as JSON. */
  payload: string
  /** The webhook-id header. */
  id: string | null | undefined
  /** The webhook-timestamp header. */
  timestamp: string | null | undefined
  /** The webhook-signature header. */
  signature: string | null | undefined
  /** What the address got when it was created. It starts with whsec_. */
  secret: string
  /** How old an event may be, in seconds. Five minutes by default. */
  toleranceSeconds?: number
}

/** verifyEvent says whether an event sent to an address of your account is from Tract and is recent. Do not act on one that is not. */
export async function verifyEvent({ payload, id, timestamp, signature, secret, toleranceSeconds = 300 }: EventCheck): Promise<boolean> {
  if (!/^whsec_[A-Za-z0-9+/]+=*$/.test(secret)) throw new TypeError('verifyEvent needs the secret of the address, which starts with whsec_')
  if (!id || !signature || !timestamp || !/^\d+$/.test(timestamp)) return false
  if (Math.abs(Date.now() / 1000 - Number(timestamp)) > toleranceSeconds) return false
  const bytes = (text: string) => Uint8Array.from(atob(text), (c) => c.charCodeAt(0))
  const key = await crypto.subtle.importKey('raw', bytes(secret.slice(6)), { name: 'HMAC', hash: 'SHA-256' }, false, ['verify'])
  const signed = new TextEncoder().encode(`${id}.${timestamp}.${payload}`)
  // There may be more than one, as when a secret is being replaced.
  for (const one of signature.split(' ')) {
    if (/^v1,[A-Za-z0-9+/]{43}=$/.test(one) && (await crypto.subtle.verify('HMAC', key, bytes(one.slice(3)), signed))) return true
  }
  return false
}
