// Builds the site's demo pages from the engine's reports: node demo/agent-audit/build.mjs
// The pages are committed in website/public/demo, so run this again after any change here.
// To refresh a report first:
//   tract reconcile provedor.csv agente.csv --tolerance 0 --tolerance-percent 0 --json resultado.json
//   tract reconcile cobranca-extrato.csv cobranca-ia.csv --tolerance 0 --tolerance-percent 0 --json cobranca-resultado.json
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
const read = (f, enc = 'utf8') => readFileSync(new URL(f, import.meta.url), enc)
const cents = (s) => Math.round(Math.abs(Number(s)) * 100)
const money = (c) => (c / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })
const sum = (list) => list.reduce((t, l) => t + l.cents, 0)
const csv = (f) => read(f).trim().split(/\r?\n/).slice(1).map((l) => {
  const [id, , amount, ref, text] = l.split(',')
  return { id, ref, text, cents: cents(amount) }
})

const pages = {
  'estorno': {
    said: 'agente.csv', moved: 'provedor.csv', report: 'resultado.json', unit: 'estornos',
    title: 'A IA disse que fez. O dinheiro bateu? | Tract',
    description: 'Demonstração: o que um agente de IA informou, conferido com o extrato do provedor de pagamento.',
    before: (d) => [`A IA disse que fez ${d.said.count} estornos.`, 'Este é o relato do agente que atende os clientes de uma loja. Para ele, deu tudo certo. Falta perguntar ao dinheiro.'],
    after: (d) => [`Saíram ${d.moved.count}. Quatro casos não batem.`, 'O extrato do provedor mostra o que a IA não contou. Os casos com problema estão marcados, com as linhas que provam cada um.'],
    heads: ['O que a IA disse', 'O que saiu da conta'], empty: ['A IA não informou', 'Nada saiu'],
    saidCell: (l) => [`Pedido ${l.ref.slice(4)}`, 'Estorno concluído'], movedCell: (l) => [`Pedido ${l.ref.slice(4)}`, `Pix, ${l.id}`],
    why: {
      extra: (r) => ['Estorno em dobro.', `A IA informou um de ${money(r.moved.cents)}, e o provedor registrou dois.`],
      amount: (r) => ['Valor errado.', `A IA informou ${money(r.said.cents)}, e saíram ${money(r.moved.cents)}.`],
      missing: (r) => ['O estorno não saiu.', `A IA informou ${money(r.said.cents)}, e o provedor não tem esse pagamento.`],
      unreported: (r) => ['Ninguém informou.', `Saíram ${money(r.moved.cents)} sem registro de nenhum agente.`],
    },
    total: (p) => `${money(sum(p.filter((r) => r.moved).map((r) => ({ cents: r.moved.cents - (r.said?.cents || 0) }))))} saíram sem explicação, e um cliente ficou sem ${money(sum(p.filter((r) => !r.moved).map((r) => r.said)))}.`,
    records: 'O que os seus agentes informaram e o extrato do provedor de pagamento, do mesmo período.',
    from: 'Ele confere tudo o que saiu, e não só o que o agente contou. Por isso acha também o que ninguém informou.',
    fiction: 'loja, pedidos e valores fictícios',
  },
  'cobranca': {
    said: 'cobranca-ia.csv', moved: 'cobranca-extrato.csv', report: 'cobranca-resultado.json', unit: 'pagamentos',
    title: 'A IA deu baixa. O dinheiro entrou? | Tract',
    description: 'Demonstração: as baixas feitas por uma IA de cobrança, conferidas com o extrato da conta.',
    before: (d) => [`A IA deu baixa em ${d.said.count} pagamentos.`, 'Ela negociou pelo WhatsApp, leu cada comprovante e marcou como pago. Falta ver se o dinheiro entrou na conta.'],
    after: (d) => [`Entraram ${d.moved.count}. Quatro casos não batem.`, 'O comprovante diz uma coisa, e o extrato diz outra. Os casos com problema estão marcados, com as linhas que provam cada um.'],
    heads: ['O que a IA deu como pago', 'O que entrou na conta'], empty: ['A IA não deu baixa', 'Nada entrou'],
    saidCell: (l) => [l.text, `Pago, ${l.ref}`], movedCell: (l) => [l.ref, `Pix recebido, ${l.id}`],
    why: {
      repeated: (r) => ['Um Pix, duas baixas.', `O mesmo comprovante de ${money(r.said.cents)} quitou dois acordos. O Tract marca o caso como ambíguo e pede que alguém decida.`],
      amount: (r) => ['Valor diferente.', `A IA deu baixa em ${money(r.said.cents)}, e entraram ${money(r.moved.cents)}.`],
      missing: (r) => ['O dinheiro não entrou.', `Havia comprovante de ${money(r.said.cents)}, e o extrato não tem esse Pix.`],
      unreported: (r) => ['Pagou e não teve baixa.', `Entraram ${money(r.moved.cents)}, e a IA não registrou. Esse cliente pode continuar sendo cobrado.`],
    },
    total: (p) => `${money(sum(p.filter((r) => r.said).map((r) => ({ cents: r.said.cents - (r.moved?.cents || 0) }))))} foram dados como pagos e não entraram. Outros ${money(sum(p.filter((r) => !r.said).map((r) => r.moved)))} entraram sem baixa.`,
    records: 'As baixas que a IA registrou e o extrato da conta ou do provedor de pagamento, do mesmo período.',
    from: 'Ele confere tudo o que entrou, e não só o que a IA registrou. Por isso acha também quem pagou e ficou sem baixa.',
    fiction: 'acordos, comprovantes e valores fictícios',
  },
}

// The engine decides what matches. Here each finding only gets a plain name.
function rowsOf(page, saidLines, movedLines) {
  const report = JSON.parse(read(page.report))
  const said = (id) => saidLines.find((l) => l.id === id), moved = (id) => movedLines.find((l) => l.id === id)
  const rows = report.pairs.map((p) => ({ said: said(p.ledger[0].external_id), moved: moved(p.statement.external_id) }))
  const paired = new Set(rows.map((r) => r.moved.ref))
  const orphans = report.orphans.map((o) => said(o.external_id))
  for (const f of report.findings.filter((f) => f.kind === 'missing_in_ledger')) {
    const line = moved(f.external_id), at = orphans.findIndex((o) => o.ref === line.ref)
    const claim = at < 0 ? undefined : orphans.splice(at, 1)[0]
    rows.push({ said: claim, moved: line, problem: claim ? 'amount' : paired.has(line.ref) ? 'extra' : 'unreported' })
  }
  for (const claim of orphans) rows.push({ said: claim, problem: paired.has(claim.ref) ? 'repeated' : 'missing' })
  const key = (r) => (r.said || r.moved).ref + (r.problem ? 1 : 0)
  return rows.sort((a, b) => key(a).localeCompare(key(b)))
}

const jsx = read('../../console/src/ui/Mark.jsx')
const T = jsx.match(/'(M84[^']+)'/)[1]
const brand = [...jsx.matchAll(/<svg[\s\S]*?<\/svg>/g)].map((m) => m[0]
  .replace('className={className} ', '').replaceAll('d={T}', `d="${T}"`).replace('fillRule', 'fill-rule')).join('')
const font = read('../../console/src/assets/mona-sans-latin.woff2', 'base64')

for (const [file, page] of Object.entries(pages)) {
  const said = csv(page.said), moved = csv(page.moved), rows = rowsOf(page, said, moved)
  const problems = rows.filter((r) => r.problem)
  if (problems.length !== 4) throw new Error(`${file} says four cases, the report has ${problems.length}`)
  const d = { said: { count: said.length }, moved: { count: moved.length } }
  const cell = (line, text) => line && [...text(line), money(line.cents)]
  const data = {
    before: page.before(d), after: page.after(d), empty: page.empty,
    totals: [said, moved].map((l) => `${l.length} ${page.unit}, ${money(sum(l))}`),
    total: page.total(problems),
    rows: rows.map((r) => ({
      said: cell(r.said, page.saidCell), moved: cell(r.moved, page.movedCell), why: r.problem && page.why[r.problem](r),
    })),
  }
  const values = {
    FONT: font, BRAND: brand, DATA: JSON.stringify(data), TITLE: page.title, DESCRIPTION: page.description,
    HEAD_SAID: page.heads[0], HEAD_MOVED: page.heads[1], RECORDS: page.records, FROM: page.from, FICTION: page.fiction,
  }
  const folder = new URL(`../../website/public/demo/${file}/`, import.meta.url)
  mkdirSync(folder, { recursive: true })
  writeFileSync(new URL('index.html', folder), read('template.html').replace(/__([A-Z_]+)__/g, (_, k) => {
    if (!(k in values)) throw new Error(`template asks for ${k}`)
    return values[k]
  }))
  console.log(file, problems.map((r) => r.problem).join(' '), '|', data.total)
}
