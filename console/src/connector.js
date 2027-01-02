// What the screen that connects any API knows, apart from how it looks.

export const auths = {
  bearer: 'Chave ou token (Bearer)',
  header: 'Chave em outro cabeçalho',
  basic: 'Usuário e senha',
  none: 'Não precisa de chave',
}

// headersOf writes the credential the way the API wants it. What was pasted may already come
// with the word Bearer.
export function headersOf({ auth, secret, header, user }) {
  const key = secret.trim()
  if (auth === 'bearer') return { Authorization: `Bearer ${key.replace(/^bearer\s+/i, '')}` }
  if (auth === 'header') return { [header.trim()]: key }
  if (auth === 'basic') return { Authorization: `Basic ${base64(`${user.trim()}:${secret}`)}` }
  return {}
}

const base64 = (text) => btoa(String.fromCharCode(...new TextEncoder().encode(text)))

export const fields = [
  { name: 'amount', label: 'Valor', required: true },
  { name: 'date', label: 'Data', required: true, hint: 'O dia em que o dinheiro caiu, se a API disser.' },
  { name: 'external_id', label: 'Identificador', hint: 'O que é único em cada linha. É ele que evita guardar a mesma duas vezes.' },
  { name: 'reference', label: 'Número do pedido', hint: 'O que também está nas suas vendas. É a melhor pista para achar o par.' },
  { name: 'description', label: 'Descrição' },
  { name: 'direction', label: 'Tipo de movimento', hint: 'Diz se entrou ou saiu, quando o valor não tem sinal.' },
]

// pick changes one field. What was said about the old one does not hold for the new.
export function pick(config, name, path) {
  const field_map = { ...config.field_map, [name]: path }
  if (!path) delete field_map[name]
  const next = { ...config, field_map }
  if (name === 'amount') next.amount_format = ''
  if (name === 'direction') next.outgoing = []
  return next
}

const plainKinds = /^(c|d|cr|dr|credit|debit|credito|debito|in|out|inflow|outflow|entrada|saida|income|expense|[+-])$/

// kindsToAsk are the kinds of movement a person has to sort. Credit and debit sort themselves.
export function kindsToAsk(preview, config) {
  const field = preview.fields.find((f) => f.path === config.field_map?.direction)
  const values = field?.values ?? []
  const fold = (v) => v.trim().toLowerCase().normalize('NFD').replace(/\p{Mn}/gu, '')
  return values.every((v) => plainKinds.test(fold(v))) ? [] : values
}

// centsExample is the biggest amount without decimals, read in the two ways it can be.
export function centsExample(preview, config) {
  const field = preview.fields.find((f) => f.path === config.field_map?.amount)
  if (!field) return null
  const digits = field.sample.replace(/\D/g, '')
  return { raw: field.sample, cents: (Number(digits) / 100).toFixed(2), whole: `${digits}.00` }
}

export const pageWays = {
  '': 'Uma resposta só',
  page: 'Número da página',
  offset: 'Quantos pular (offset)',
  cursor: 'Um código que vem na resposta',
  last_id: 'O identificador da última linha',
  link: 'Um endereço que vem na resposta',
}

// pagesSay tells how the reading of the next pages went. ok is null when only the person can know.
export function pagesSay(preview) {
  if (preview.second_page_problem === 'same') return { ok: false, text: 'A segunda página veio igual à primeira. O nome do parâmetro não é esse.' }
  if (preview.second_page_problem === 'missing') return { ok: false, text: 'A resposta não tem o campo que leva à próxima página.' }
  if (preview.second_page_problem === 'refused') return { ok: false, text: 'A API recusou o pedido da segunda página.' }
  if (preview.second_page > 0) return { ok: true, text: `Há mais páginas, e o Tract sabe lê-las: a segunda trouxe ${preview.second_page}.` }
  if (preview.total > preview.count) return { ok: false, text: `A API diz ter ${preview.total} linhas, e vieram ${preview.count}. Diga abaixo como pedir o resto, ou o extrato fica incompleto.` }
  if (preview.may_have_more) return { ok: null, text: `Vieram exatamente ${preview.count} linhas. Se você sabe que há mais, diga abaixo como pedir a próxima página.` }
  return { ok: true, text: 'Veio tudo numa página só.' }
}

const problems = [
  [/the address is not complete/, 'O endereço está incompleto. Ele começa com https:// e costuma terminar com o que você quer listar, como /v1/pagamentos.'],
  [/has to start with https/, 'O endereço precisa começar com https, porque a sua chave vai junto.'],
  [/did not answer with JSON/, 'Este endereço abriu uma página, e não uma API. Procure na documentação o endereço que devolve JSON.'],
  [/has no list of records|expected a JSON array/, 'A API respondeu, mas sem uma lista. Procure o endereço que lista os pagamentos ou movimentos.'],
  [/answered with nothing/, 'A API respondeu vazio.'],
  [/not a public address|is not in allowed_hosts|unsupported scheme|userinfo/, 'Este endereço não pode ser usado. Ele precisa ser público e não levar usuário e senha.'],
  [/unexpected status 404/, 'O endereço não existe nessa API (erro 404). Confira se ele foi copiado inteiro.'],
]

// problemOf says in plain words what the preview answered, or nothing when the general text is enough.
export const problemOf = (message) => problems.find(([pattern]) => pattern.test(message || ''))?.[1] ?? ''
