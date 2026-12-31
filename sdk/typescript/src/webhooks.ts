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

/** verifyWebhook says whether a notice is from Tract and is recent. Do not act on one that is not. */
export async function verifyWebhook({ payload, signature, timestamp, secret, toleranceSeconds = 300 }: WebhookCheck): Promise<boolean> {
  if (!secret) throw new TypeError('verifyWebhook needs the secret, or anybody could sign')
  if (!signature || !/^[0-9a-f]{64}$/.test(signature) || !timestamp || !/^\d+$/.test(timestamp)) return false
  if (Math.abs(Date.now() / 1000 - Number(timestamp)) > toleranceSeconds) return false
  const bytes = new TextEncoder()
  const key = await crypto.subtle.importKey('raw', bytes.encode(secret), { name: 'HMAC', hash: 'SHA-256' }, false, ['verify'])
  // verify compares in constant time.
  return crypto.subtle.verify('HMAC', key, Uint8Array.from(signature.match(/../g)!, (h) => parseInt(h, 16)), bytes.encode(`${timestamp}.${payload}`))
}
