// A Cloudflare Worker with two jobs, both on a cron that runs every five minutes.
//
// It keeps a free Render service awake: Render only stops a service after fifteen minutes
// without a visit. /health does not touch the database while nobody uses Tract, so the
// database still sleeps.
//
// And it writes down whether Tract answered, for the status page of the site. That needs a KV
// namespace bound as ESTADO. Without it, it only does the first job.
const SITE = 'https://tractledger.onrender.com/health'
const DIAS = 90

async function visitar() {
  const inicio = Date.now()
  try {
    // Waking up takes about a minute.
    const resposta = await fetch(SITE, { signal: AbortSignal.timeout(90_000), cf: { cacheTtl: 0 } })
    const corpo = await resposta.text()
    return { no_ar: resposta.ok, ms: Date.now() - inicio, motivo: resposta.ok ? '' : `${resposta.status} ${corpo.slice(0, 200)}` }
  } catch (erro) {
    return { no_ar: false, ms: Date.now() - inicio, motivo: String(erro) }
  }
}

// anotar adds a visit to its day, and forgets the days that are too old.
function anotar(estado, visita, agora) {
  const dia = agora.toISOString().slice(0, 10)
  const limite = new Date(agora.getTime() - (DIAS - 1) * 86_400_000).toISOString().slice(0, 10)
  const dias = Object.fromEntries(Object.entries(estado?.dias ?? {}).filter(([d]) => d >= limite))
  const [boas, todas] = dias[dia] ?? [0, 0]
  dias[dia] = [boas + (visita.no_ar ? 1 : 0), todas + 1]
  return { agora: { no_ar: visita.no_ar, ms: visita.ms, em: agora.toISOString() }, dias }
}

export default {
  async scheduled(evento, env) {
    const visita = await visitar()
    if (env.ESTADO) {
      const estado = await env.ESTADO.get('estado', 'json')
      await env.ESTADO.put('estado', JSON.stringify(anotar(estado, visita, new Date(evento.scheduledTime))))
    }
    // An error here shows as a failed run in the dashboard.
    if (!visita.no_ar) throw new Error(visita.motivo)
  },

  // What the status page reads. It says nothing about any account.
  async fetch(pedido, env) {
    if (pedido.method !== 'GET') return new Response(null, { status: 405 })
    const estado = env.ESTADO ? await env.ESTADO.get('estado') : null
    return new Response(estado ?? 'null', {
      headers: { 'Content-Type': 'application/json', 'Access-Control-Allow-Origin': '*', 'Cache-Control': 'public, max-age=60' },
    })
  },
}
