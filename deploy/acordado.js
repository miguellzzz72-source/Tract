// A Cloudflare Worker that keeps a free Render service awake: a cron runs it every five
// minutes, and Render only stops a service after fifteen without a visit. /health does not
// touch the database while nobody uses Tract, so the database still sleeps.
const SITE = 'https://tractledger.onrender.com/health'

export default {
  async scheduled() {
    // Waking up takes about a minute. An error here shows as a failed run in the dashboard.
    const answer = await fetch(SITE, { signal: AbortSignal.timeout(90_000), cf: { cacheTtl: 0 } })
    const body = await answer.text()
    if (!answer.ok) throw new Error(`${answer.status} ${body.slice(0, 200)}`)
    console.log(body)
  },
}
